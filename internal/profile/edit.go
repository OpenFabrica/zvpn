package profile

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

type Fields struct {
	Description, Host, Port string
	Mode                    int
	Cover, GM               bool
}

type Editor struct {
	Fields
	original Fields
	path     string
	digest   [32]byte
}

func (e *Editor) Changed() bool { return e.Fields != e.original }

func Edit(path string) (*Editor, error) {
	name := strings.ToLower(filepath.Base(path))
	if filepath.Ext(name) != ".ini" || name == "sysconfig.ini" || name == "key.ini" {
		return nil, errors.New("请选择 UniVPN 连接配置文件")
	}
	data, err := source(path)
	if err != nil {
		return nil, errors.New("无法读取配置，请检查文件位置和权限")
	}
	m, err := editable(data)
	if err != nil {
		return nil, err
	}
	return &Editor{Fields: m, original: m, path: path, digest: sha256.Sum256(data)}, nil
}

func editable(data []byte) (Fields, error) {
	_, _, encodingErr := decodeText(data)
	cfg, err := parseINI(data, false)
	if err != nil || encodingErr != nil || bytes.IndexByte(data, 0) >= 0 {
		return Fields{}, errors.New("配置文件格式异常，无法安全编辑")
	}
	m := cfg["global"]
	if m["iconnectiontype"] != "1" {
		return Fields{}, errors.New("仅支持修改 SSL VPN 连接")
	}
	f := Fields{Description: m["description"], Host: m["gatewayaddress"], Port: m["gatewayport"], Cover: m["iroutecoverenable"] == "1", GM: m["igmalgorithmenable"] == "1"}
	if f.Port == "" {
		f.Port = "443"
	}
	switch m["tunnelmode"] {
	case "", "2":
		f.Mode = 2
	case "0":
		f.Mode = 0
	case "1":
		f.Mode = 1
	default:
		return Fields{}, errors.New("未知隧道模式，已保留原配置")
	}
	for _, k := range []string{"iroutecoverenable", "igmalgorithmenable"} {
		if v := m[k]; v != "" && v != "0" && v != "1" {
			return Fields{}, errors.New("原配置选项格式异常，无法安全编辑")
		}
	}
	return f, nil
}

func (f Fields) Endpoint() (string, error) {
	host := strings.TrimSpace(f.Host)
	if !validHost(host) {
		return "", errors.New("远程网关地址应为 IPv4 地址或域名，不含协议和端口")
	}
	port, err := strconv.ParseUint(strings.TrimSpace(f.Port), 10, 16)
	if err != nil || port == 0 {
		return "", errors.New("端口应为 1 到 65535 之间的整数")
	}
	return net.JoinHostPort(host, strconv.Itoa(int(port))), nil
}

func (f Fields) normalized() (Fields, error) {
	if _, err := f.Endpoint(); err != nil {
		return f, err
	}
	if f.Mode < 0 || f.Mode > 2 {
		return f, errors.New("请选择隧道模式")
	}
	if !utf8.ValidString(f.Description) || strings.ContainsAny(f.Description, "\x00\r\n") || len(f.Description) > 4096 {
		return f, errors.New("描述应为单行文本，最长 4096 字节")
	}
	f.Description = strings.TrimSpace(f.Description)
	f.Host = strings.TrimSpace(f.Host)
	f.Port = strings.TrimSpace(f.Port)
	return f, nil
}

func (f Fields) values() []string {
	flag := func(v bool) string {
		if v {
			return "1"
		}
		return "0"
	}
	return []string{f.Description, f.Host, f.Port, strconv.Itoa(f.Mode), flag(f.Cover), flag(f.GM)}
}

// Patch only changed GLOBAL values. Never reserialize vendor extensions,
// comments, other sections, CRLF, or the byte order mark.
func (e *Editor) patch(data []byte) ([]byte, error) {
	next, err := e.Fields.normalized()
	if err != nil {
		return nil, err
	}
	names := []string{"Description", "GatewayAddress", "GatewayPort", "TunnelMode", "iroutecoverEnable", "igmalgorithmEnable"}
	before, after := e.original.values(), next.values()
	text, encoding, err := decodeText(data)
	if err != nil {
		return nil, err
	}
	lines := strings.SplitAfter(text, "\n")
	global, found := false, false
	insert := len(lines)
	newline := "\n"
	if bytes.Contains(data, []byte("\r\n")) {
		newline = "\r\n"
	}
	for i, line := range lines {
		trimmed := strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			if global {
				insert = i
			}
			global = strings.EqualFold(strings.TrimSpace(trimmed[1:len(trimmed)-1]), "global")
			if global && found {
				return nil, errors.New("存在多个 GLOBAL 配置段，已取消保存")
			}
			found = found || global
			continue
		}
		if !global {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		for j, k := range names {
			if before[j] == after[j] || !strings.EqualFold(strings.TrimSpace(key), k) {
				continue
			}
			start := len(value) - len(strings.TrimLeft(value, " \t"))
			end := max(start, len(strings.TrimRight(value, " \t\r\n")))
			lines[i] = key + "=" + value[:start] + after[j] + value[end:]
			before[j] = after[j]
		}
	}
	var out strings.Builder
	out.WriteString(strings.Join(lines[:insert], ""))
	for j, k := range names {
		if before[j] == after[j] {
			continue
		}
		if !strings.HasSuffix(out.String(), "\n") {
			out.WriteString(newline)
		}
		out.WriteString(k + " = " + after[j] + newline)
	}
	out.WriteString(strings.Join(lines[insert:], ""))
	result, err := encodeText(out.String(), encoding)
	if err != nil {
		return nil, errors.New("描述包含原配置编码不支持的字符")
	}
	if got, err := editable(result); err != nil || got != next || len(result) > maxSize {
		return nil, errors.New("修改后的配置校验失败，原文件未变")
	}
	return result, nil
}

var (
	ErrConflict    = errors.New("配置已在其他地方修改。请取消编辑并刷新后重试。")
	errNotWritable = errors.New("无法写入配置，请检查文件是否存在且可写")
	errInUse       = errors.New("文件正在被其他程序使用，请稍后重试")
)

func (e *Editor) backupPath(dir string) string {
	return filepath.Join(dir, fmt.Sprintf("%x.ini.bak", sha256.Sum256([]byte(e.path))))
}

// Previous returns just the editable values. Restoring a draft must not
// overwrite any new fields UniVPN added since the last edit.
func (e *Editor) Previous(dir string) (Fields, bool) {
	data, err := source(e.backupPath(dir))
	if err != nil {
		return Fields{}, false
	}
	f, err := editable(data)
	return f, err == nil && f != e.original
}

func (e *Editor) Save(backupDir string) error {
	file, err := openLocked(e.path)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0222 == 0 {
		return errors.New("配置文件不可写")
	}
	current, err := source(e.path)
	if err != nil || sha256.Sum256(current) != e.digest {
		return ErrConflict
	}
	updated, err := e.patch(current)
	if err != nil {
		return err
	}
	if bytes.Equal(updated, current) {
		return nil
	}
	if err = os.MkdirAll(backupDir, 0700); err != nil {
		return errors.New("无法创建备份目录，原文件未变")
	}
	backup := e.backupPath(backupDir)
	if err = replace(backup, current, 0600, nil); err != nil {
		return errors.New("无法备份配置，原文件未变")
	}
	err = replace(e.path, updated, info.Mode().Perm(), func() error {
		latest, err := os.Lstat(e.path)
		if err != nil || !os.SameFile(info, latest) || latest.Mode() != info.Mode() {
			return ErrConflict
		}
		data, err := source(e.path)
		if err != nil || !bytes.Equal(current, data) {
			return ErrConflict
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrConflict) {
			return err
		}
		return errors.New("配置保存失败，请检查目录权限和磁盘空间")
	}
	return nil
}

func replace(path string, data []byte, mode os.FileMode, check func() error) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".zvpn-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = matchPermissions(f, path, mode)
	if err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if check != nil {
		if err = check(); err != nil {
			return err
		}
	}
	return replaceFile(f.Name(), path)
}
