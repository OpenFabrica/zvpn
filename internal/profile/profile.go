// Package profile reads UniVPN profiles and edits explicitly selected SSL
// settings. Vendor credentials and session metadata are never written.
package profile

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"unicode/utf8"
)

type Profile struct {
	Path, Name, Gateway, User string
	Mode, Description         string
	Cover                     bool
	Last                      bool
	Problem                   string
}

func DefaultDir() (string, error) {
	if runtime.GOOS == "windows" {
		settings, err := os.UserConfigDir()
		return filepath.Join(settings, "UniVPN", "config"), err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".UniVPN", "config"), nil
}

// Load keeps invalid items visible so a malformed export cannot hide good ones.
func Load(dir string) ([]Profile, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, errors.New("无法读取配置目录，请选择包含 UniVPN .ini 文件的文件夹")
	}
	var profiles []Profile
	for _, e := range entries {
		if !e.Type().IsRegular() || !strings.EqualFold(filepath.Ext(e.Name()), ".ini") || strings.EqualFold(e.Name(), "sysconfig.ini") || strings.EqualFold(e.Name(), "key.ini") {
			continue
		}
		profiles = append(profiles, Read(filepath.Join(dir, e.Name())))
	}
	if strings.EqualFold(filepath.Base(dir), "config") {
		meta, err := readINI(filepath.Join(filepath.Dir(dir), "sysconfig.ini"), true)
		if err == nil {
			for i := range profiles {
				p := &profiles[i]
				p.Last = meta["advanced"]["clientlastaccesssession"] == filepath.Base(p.Path)
				for section, m := range meta {
					if strings.HasPrefix(section, "session") && m["profilename"] == filepath.Base(p.Path) {
						p.User = m["profileuser"]
						break
					}
				}
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return profiles, errors.New("无法读取 sysconfig.ini，请手动填写用户名")
		}
	}
	return profiles, nil
}

func Read(path string) Profile {
	p := Profile{Path: path, Name: strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))}
	cfg, err := readINI(path, false)
	if err != nil {
		p.Problem = "无法解析配置，请检查文件格式和权限"
		return p
	}
	m := cfg["global"]
	p.Description = m["description"]
	p.Mode = m["tunnelmode"]
	p.Cover = m["iroutecoverenable"] == "1"
	host := m["gatewayaddress"]
	port := m["gatewayport"]
	if port == "" {
		port = "443"
	}
	n, err := strconv.ParseUint(port, 10, 16)
	switch {
	case m == nil:
		p.Problem = "缺少 [GLOBAL] 配置段"
	case m["iconnectiontype"] != "1":
		p.Problem = "仅支持 UniVPN SSL VPN 配置"
	case !validHost(host):
		p.Problem = "请检查 GatewayAddress 网关地址"
	case err != nil || n == 0:
		p.Problem = "请检查 GatewayPort 端口"
	default:
		p.Gateway = net.JoinHostPort(host, strconv.Itoa(int(n)))
		switch {
		case enabled(m["igmalgorithmenable"]):
			p.Problem = "国密连接需要使用原客户端"
		case m["sign_certificate"] != "" || m["encryp_certificate"] != "":
			p.Problem = "证书认证需要使用原客户端"
		case enabled(m["preflinkenable"]):
			p.Problem = "多网关优选需要使用原客户端"
		case p.Mode != "" && p.Mode != "0" && p.Mode != "2":
			p.Problem = "快速传输需要原客户端。使用 ZVPN 请选择可靠传输或自适应模式。"
		}
	}
	return p
}

func enabled(v string) bool { return v != "" && v != "0" }

func validHost(host string) bool {
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.Is4() && !ip.IsUnspecified() && !ip.IsMulticast()
	}
	if len(host) > 253 || strings.Trim(host, "0123456789.") == "" {
		return false
	}
	for _, part := range strings.Split(host, ".") {
		if len(part) == 0 || len(part) > 63 || part[0] == '-' || part[len(part)-1] == '-' {
			return false
		}
		for _, c := range part {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}

type ini map[string]map[string]string

const maxSize = 1 << 20

func source(path string) ([]byte, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}

	if !fi.Mode().IsRegular() || fi.Size() > maxSize {
		return nil, errors.New("invalid INI file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !os.SameFile(fi, info) {
		return nil, errors.New("配置文件已被替换")
	}
	data, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if len(data) > maxSize {
		return nil, errors.New("配置文件过大")
	}
	return data, err
}

func readINI(path string, metadata bool) (ini, error) {
	data, err := source(path)
	if err != nil {
		return nil, err
	}
	defer clear(data)
	return parseINI(data, metadata)
}

func parseINI(data []byte, metadata bool) (ini, error) {
	cfg := ini{}
	section := ""
	text, _, err := decodeText(data)
	if err != nil {
		text = string(data)
	}
	s := bufio.NewScanner(strings.NewReader(text))
	for s.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(s.Text(), "\ufeff"))
		if line == "" || line[0] == ';' || line[0] == '#' {
			continue
		}
		if line[0] == '[' && strings.HasSuffix(line, "]") {
			section = strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		if metadata {
			if !(section == "advanced" && key == "clientlastaccesssession" || strings.HasPrefix(section, "session") && (key == "profilename" || key == "profileuser")) {
				continue
			}
		} else {
			if section != "global" {
				continue
			}
			switch key {
			case "description", "gatewayaddress", "gatewayport", "iconnectiontype", "tunnelmode", "iroutecoverenable", "igmalgorithmenable", "sign_certificate", "encryp_certificate", "preflinkenable":
			default:
				continue
			}
		}
		value = strings.TrimSpace(value)
		if !utf8.ValidString(value) || strings.ContainsRune(value, 0) {
			return nil, errors.New("invalid text")
		}
		if cfg[section] == nil {
			cfg[section] = map[string]string{}
		}
		if _, found := cfg[section][key]; found {
			return nil, fmt.Errorf("duplicate field %s", key)
		}
		cfg[section][key] = value
	}
	return cfg, s.Err()
}
