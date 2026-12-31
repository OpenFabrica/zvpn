const MOTION = { enter: Easing.easeOutExpo, draw: Easing.easeInOutCubic, pop: Easing.easeOutBack };

const COLOR = {
  night: '#0a1c4d', blue: '#1f5fe0', deepBlue: '#1b54cc', teal: '#12999a', paper: '#eaf0f9',
  ink: '#111a2e', muted: '#5b6472', outline: '#b9c3d0', idle: '#c6d0dd', side: '#e2e8f1', white: '#ffffff',
};

const SHIELD = 'M512 224 C530 224 673 280 726 302 Q756 314 756 347 L756 485 C756 632 655 726 535 792 Q512 804 489 792 C369 726 268 632 268 485 L268 347 Q268 314 298 302 C351 280 494 224 512 224Z';
const LETTER_Z = 'M421 405H603L423 596H603';
const NETWORKS = ['10.20.0.0/16', '10.36.0.0/16', '10.50.8.0/24', '172.20.0.0/16', '192.168.40.0/24'];
const MAP = { laptop: [190, 440], gateway: [700, 440], laneStart: 262, laneEnd: 628, labelX: 884 };
const networkY = (index) => 312 + index * 64;

const progress = (T, start, end, ease) => animate({ from: 0, to: 1, start, end, ease })(T);
const mix = (from, to, amount) => from + (to - from) * amount;
const windowed = (T, start, end, fade = 0.35) => progress(T, start, start + fade, MOTION.enter) * (1 - progress(T, end - fade, end, MOTION.draw));

function cameraAt(T) {
  const times = [8.2, 9.1, 11.5, 12.5, 14.1, 15.0, 18.6, 20.4, 22.0, 23.0, 28.0];
  const along = (values) => interpolate(times, values, MOTION.draw)(T);
  return {
    x: along([720, 720, 690, 260, 249, 316, 300, 92, 81, 60, 48]),
    y: along([1140, 170, 160, 12, 8, 76, 62, -182, -192, -105, -114]),
    scale: along([1, 1, 1, 1.25, 1.27, 1.15, 1.18, 1.55, 1.57, 1.5, 1.52]),
  };
}

const paperTopAt = (T, CUES) => mix(1100, 0, progress(T, CUES.Profiles - 0.45, CUES.Profiles + 0.3, MOTION.draw));

function Shield({ x, y, size, body, letter, outline = 1, fill = 1, letterDraw = 1, tile = 0 }) {
  const scale = size / 580;
  return (
    <g transform={`translate(${x} ${y}) scale(${scale}) translate(-512 -512)`}>
      <rect x="102" y="102" width="820" height="820" rx="190" fill={COLOR.blue} opacity={tile} />
      <path d={SHIELD} fill={body} opacity={fill} />
      <path d={SHIELD} fill="none" stroke={body} strokeWidth="16" pathLength="1" strokeDasharray="1 1" strokeDashoffset={1 - outline} opacity={outline > 0 ? 1 : 0} />
      <path d={LETTER_Z} fill="none" stroke={letter} strokeWidth="64" strokeLinecap="round" strokeLinejoin="round" pathLength="1" strokeDasharray="1 1.2" strokeDashoffset={1 - letterDraw} opacity={letterDraw > 0 ? 1 : 0} />
    </g>
  );
}

function Laptop({ x, y, size, stroke, fill }) {
  return (
    <g transform={`translate(${x} ${y}) scale(${size / 100})`} fill="none" stroke={stroke} strokeWidth="5" strokeLinejoin="round" strokeLinecap="round">
      <rect x="-32" y="-28" width="64" height="44" rx="6" fill={fill} />
      <path d="M-46 26H46" />
    </g>
  );
}

function Backdrop({ T, CUES }) {
  const blueRadius = mix(0, 1250, progress(T, CUES.Logo + 1, CUES.Logo + 1.7, MOTION.draw));
  const paperTop = paperTopAt(T, CUES);
  const finale = progress(T, CUES.Finale - 0.15, CUES.Finale + 0.6, MOTION.draw);
  const drift = (T * 14) % 60;
  const dots = T > CUES.Profiles + 0.2 ? { fill: '#c7d3e6', opacity: 0.75 } : { fill: '#ffffff', opacity: 0.13 };
  return (
    <g>
      <rect width="1920" height="1080" fill={COLOR.night} />
      <circle cx="960" cy="540" r={blueRadius} fill={COLOR.blue} />
      <rect y={paperTop} width="1920" height="1180" rx={Math.min(48, paperTop)} fill={COLOR.paper} />
      <pattern id="dots" width="60" height="60" patternUnits="userSpaceOnUse" x={-drift} y={-drift * 0.5}>
        <circle cx="30" cy="30" r="2.2" {...dots} />
      </pattern>
      <rect width="1920" height="1080" fill="url(#dots)" />
      <circle cx={mix(1156, 960, finale)} cy="546" r={mix(0, 1300, finale)} fill={COLOR.blue} />
    </g>
  );
}

function OpeningGap({ T, CUES }) {
  const leaves = progress(T, CUES.Logo + 0.95, CUES.Logo + 1.35, MOTION.draw);
  const arrival = (delay) => progress(T, CUES.Gap + delay, CUES.Gap + delay + 0.7, MOTION.enter);
  const attempts = [1, 2, 3].map((second) => CUES.Gap + second);
  const places = [['代码仓库', 'Git repos'], ['内部系统', 'Internal apps'], ['数据库', 'Databases'], ['文件共享', 'File shares']];
  return (
    <g opacity={1 - leaves}>
      <g opacity={arrival(0.1)} transform={`translate(${mix(-60, 0, arrival(0.1))} 0)`}>
        <rect x="320" y="470" width="170" height="170" rx="44" fill="none" stroke="#6f8bd0" strokeWidth="3" />
        <Laptop x={405} y={557} size={128} stroke="#ffffff" fill="none" />
        <text x="405" y="694" textAnchor="middle" fontSize="30" fontWeight="600" fill="#ffffff">你的电脑</text>
        <text x="405" y="730" textAnchor="middle" fontSize="25" fill="#a9bbea">Your computer</text>
      </g>
      {places.map(([place, placeInEnglish], index) => {
        const shown = arrival(0.35 + index * 0.12);
        return (
          <g key={place} opacity={shown} transform={`translate(${mix(70, 0, shown)} ${385 + index * 92})`}>
            <rect x="1300" width="370" height="72" rx="16" fill="#132a68" stroke="#3b56a3" strokeWidth="2" />
            <circle cx="1334" cy="36" r="7" fill="#6f8bd0" />
            <text x="1358" y="46" fontSize="28" fontWeight="600" fill="#dfe8ff">{place}</text>
            <text x="1646" y="45" textAnchor="end" fontSize="23" fill="#a9bbea">{placeInEnglish}</text>
          </g>
        );
      })}
      <path d={`M510 555H${mix(510, 1282, progress(T, CUES.Gap + 0.5, CUES.Gap + 1.1, MOTION.draw))}`} stroke="#3b56a3" strokeWidth="4" strokeDasharray="4 16" strokeLinecap="round" />
      {attempts.map((start) => {
        const travel = progress(T, start - 0.45, start, MOTION.draw);
        const fall = progress(T, start, start + 0.55, MOTION.draw);
        const isMoving = T > start - 0.45 && T < start + 0.55;
        return (
          <g key={start} opacity={isMoving ? 1 - fall : 0}>
            <rect x={mix(510, 868, travel) - fall * 46} y={544 + fall * fall * 190} width="34" height="22" rx="6" fill="#ffffff" transform={`rotate(${fall * -70} ${mix(527, 885, travel)} ${555 + fall * 190})`} />
            <circle cx="905" cy="555" r={mix(4, 70, fall)} fill="none" stroke="#ff8b7a" strokeWidth={mix(7, 0, fall)} opacity={travel >= 1 ? 1 : 0} />
          </g>
        );
      })}
    </g>
  );
}

function Headline({ T, from, to, english, children }) {
  const shown = windowed(T, from, to);
  return (
    <g textAnchor="middle" opacity={shown} transform={`translate(0 ${mix(34, 0, progress(T, from, from + 0.6, MOTION.enter))})`}>
      <text x="960" y="214" fontSize="76" fontWeight="700" letterSpacing="1" fill="#ffffff">{children}</text>
      <text x="960" y="284" fontSize="40" fontWeight="500" fill="#b9c9f3">{english}</text>
    </g>
  );
}

function Brand({ T, CUES }) {
  const appears = CUES.Logo;
  const settle = progress(T, appears + 1.6, appears + 2.3, MOTION.draw);
  const dock = progress(T, CUES.Profiles - 0.3, CUES.Profiles + 0.5, MOTION.draw);
  const finale = progress(T, CUES.Finale + 0.1, CUES.Finale + 0.8, MOTION.draw);
  const landing = progress(T, appears + 0.95, appears + 1.35, MOTION.pop);
  const breathing = Math.sin(T * 2) * 3;
  const x = mix(mix(mix(960, 640, settle), 104, dock), 700, finale);
  const y = mix(mix(540 + breathing * (1 - dock), 82, dock), 400, finale);
  const size = mix(mix(mix(250, 330, landing), 46, dock), 230, finale);
  const wordSize = mix(mix(230, 40, dock), 190, finale);
  const wordX = mix(mix(850, 142, dock) + Math.sin(dock * Math.PI) * 60, 850, finale);
  const wordBaseline = mix(mix(600, 96, dock), 468, finale);
  const isOnPaper = paperTopAt(T, CUES) < wordBaseline - wordSize * 0.4 && finale < 0.3;
  const yieldToWindow = windowed(T, CUES.Connect - 0.35, CUES.Split + 0.9);
  const tagline = windowed(T, appears + 2.5, CUES.Profiles - 0.25);
  return (
    <g opacity={1 - yieldToWindow}>
      <Shield x={x} y={y} size={size} body={COLOR.white} letter={COLOR.blue} tile={isOnPaper ? 1 - finale : 0}
        outline={progress(T, appears, appears + 0.9, MOTION.draw)} fill={progress(T, appears + 0.95, appears + 1.1, MOTION.draw)} letterDraw={progress(T, appears + 1.05, appears + 1.6, MOTION.draw)} />
      {'ZVPN'.split('').map((letter, index) => {
        const rise = progress(T, appears + 1.85 + index * 0.08, appears + 2.5 + index * 0.08, MOTION.enter);
        const advance = [0, 0.62, 1.3, 1.93][index] * wordSize;
        return <text key={index} x={wordX + advance} y={wordBaseline + mix(90, 0, rise)} fontSize={wordSize} fontWeight="800" fill={isOnPaper ? COLOR.ink : COLOR.white} opacity={rise}>{letter}</text>;
      })}
      <text x="858" y="690" fontSize="44" fontWeight="500" fill="#ffffff" opacity={tagline}>开源的原生 UniVPN 客户端</text>
      <text x="858" y="744" fontSize="36" fontWeight="500" fill="#d5e2ff" opacity={tagline}>Open-source native UniVPN client</text>
    </g>
  );
}

function ProfileFile({ T, CUES }) {
  const start = CUES.Profiles;
  const shown = progress(T, start + 0.3, start + 1.0, MOTION.enter) * (1 - progress(T, start + 3.4, start + 3.9, MOTION.draw));
  const lines = [['[GLOBAL]', ''], ['iConnectionType', '1'], ['GatewayAddress', 'vpn.example.org'], ['GatewayPort', '443'], ['TunnelMode', '2']];
  return (
    <g opacity={shown} transform={`translate(${mix(-120, 0, shown)} ${Math.sin(T * 1.4) * 5})`}>
      <rect x="110" y="282" width="520" height="440" rx="20" fill="#0f1c40" />
      <path d="M110 344H630" stroke="#2a3b70" strokeWidth="2" />
      <text x="142" y="323" fontSize="26" fontWeight="600" fill="#ffffff">研发网.ini</text>
      {lines.map(([name, value], index) => {
        const typed = progress(T, start + 0.7 + index * 0.12, start + 1.05 + index * 0.12, MOTION.enter);
        const isPicked = (index === 2 || index === 3) && T > start + 2.0;
        return (
          <g key={name} opacity={typed} className="mono">
            <rect x="130" y={372 + index * 64} width="480" height="50" rx="8" fill={COLOR.blue} opacity={isPicked ? 0.55 * (1 - progress(T, start + 2.7, start + 3.2, MOTION.draw)) : 0} />
            <text className="mono" x="146" y={405 + index * 64} fontSize="23" fill={index === 0 ? '#8db4ff' : '#b8c6ea'}>{name}{value && <tspan fill="#6f8bd0"> = </tspan>}<tspan fill="#ffffff">{value}</tspan></text>
          </g>
        );
      })}
    </g>
  );
}

function FlyingValues({ T, CUES, camera }) {
  const values = [
    { text: '研发网', start: CUES.Profiles + 1.5, from: [142, 323], to: [44, 101], size: [26, 19], className: '' },
    { text: 'vpn.example.org:443', start: CUES.Profiles + 2.0, from: [376, 533], to: [358, 126], size: [23, 18], className: 'mono' },
  ];
  return values.map(({ text, start, from, to, size, className }) => {
    const flight = progress(T, start, start + 0.6, MOTION.draw);
    const target = [camera.x + to[0] * camera.scale, camera.y + to[1] * camera.scale];
    const lift = Math.sin(flight * Math.PI) * 90;
    const isFlying = T > start && flight < 1;
    return <text key={text} className={className} x={mix(from[0], target[0], flight)} y={mix(from[1], target[1], flight) - lift} fontSize={mix(size[0], size[1], flight) + Math.sin(flight * Math.PI) * 10} fontWeight="700" fill={COLOR.blue} opacity={isFlying ? 1 : 0}>{text}</text>;
  });
}

function AppWindow({ T, CUES, scope }) {
  const click = CUES.Connect + 2;
  const nameArrived = progress(T, CUES.Profiles + 2.05, CUES.Profiles + 2.3, MOTION.pop);
  const gatewayArrived = progress(T, CUES.Profiles + 2.55, CUES.Profiles + 2.8, MOTION.enter);
  const chrome = 1 - progress(T, CUES.Split, CUES.Split + 0.7, MOTION.draw);
  const collapse = progress(T, click + 0.1, click + 0.8, MOTION.draw);
  const form = progress(T, CUES.Profiles + 2.6, CUES.Profiles + 3.1, MOTION.enter) * (1 - progress(T, click, click + 0.25, MOTION.draw));
  const morph = progress(T, click + 0.03, click + 0.6, MOTION.draw);
  const isPressed = T > click - 0.06 && T < click + 0.12;
  const sidebar = mix(230, 0, collapse);
  const passwordLength = Math.floor(interpolate([CUES.Connect + 0.7, CUES.Connect + 1.4], [0, 8], Easing.linear)(T));
  const bannerText = progress(T, click + 0.5, click + 0.85, MOTION.enter);
  const connected = progress(T, click + 1.0, click + 1.35, MOTION.pop);
  const seconds = Math.max(0, Math.floor(T - click - 1));
  const button = { x: mix(430, 32, morph), y: mix(470, 64, morph) + (isPressed ? 2 : 0), width: mix(610, 1056, morph), height: mix(58, 124, morph) };
  return (
    <g opacity={chrome}>
      {[5, 11, 18].map((offset) => <rect key={offset} x={-offset} y={offset * 0.4} width={1120 + offset * 2} height={720 + offset} rx={20 + offset} fill="#0b2560" opacity="0.035" />)}
      <rect width="1120" height="720" rx="20" fill="#f5f8fc" stroke="#cfd8e5" strokeWidth="1.5" />
      <clipPath id={`${scope}-window`}><rect width="1120" height="720" rx="20" /></clipPath>
      <g clipPath={`url(#${scope}-window)`}>
        <g transform={`translate(${sidebar - 230} 0)`}>
          <rect width="230" height="720" fill={COLOR.side} />
          <rect x="16" y="72" width="198" height="46" rx="9" fill="#d3e2ff" opacity={nameArrived} />
          <text x="44" y="101" fontSize="19" fontWeight="700" fill={COLOR.deepBlue} opacity={nameArrived}>研发网</text>
          <text x="44" y="151" fontSize="19" fill={COLOR.muted} opacity={nameArrived}>测试环境</text>
        </g>
        {['#ff5f57', '#febc2e', '#28c840'].map((color, index) => <circle key={color} cx={28 + index * 24} cy="32" r="7.5" fill={color} />)}
      </g>
      <g opacity={1 - progress(T, click, click + 0.25, MOTION.draw)}>
        <text x="270" y="92" fontSize="33" fontWeight="700" fill={COLOR.ink} opacity={nameArrived}>研发网</text>
        <circle cx="277" cy="120" r="6" fill={COLOR.muted} opacity={gatewayArrived} />
        <text x="291" y="126" fontSize="18" fontWeight="600" fill={COLOR.ink} opacity={gatewayArrived}>未连接</text>
        <text className="mono" x="358" y="126" fontSize="18" fill={COLOR.muted} opacity={gatewayArrived}>vpn.example.org:443</text>
      </g>
      <g opacity={form} transform={`translate(0 ${mix(24, 0, form)})`}>
        <rect x="262" y="164" width="826" height="396" rx="16" fill="#ffffff" stroke="#dbe2ec" strokeWidth="1.5" />
        {['接入方式', '用户名', '密码'].map((label, index) => <text key={label} x="294" y={226 + index * 86} fontSize="20" fill={COLOR.muted}>{label}</text>)}
        <rect x="430" y="194" width="610" height="50" rx="10" fill={COLOR.side} />
        <rect x="434" y="198" width="301" height="42" rx="8" fill="#ffffff" />
        <text x="584" y="226" textAnchor="middle" fontSize="20" fontWeight="650" fill={COLOR.ink}>系统分流</text>
        <text x="888" y="226" textAnchor="middle" fontSize="20" fill={COLOR.muted}>本地代理</text>
        <rect x="430" y="278" width="610" height="54" rx="10" fill="#ffffff" stroke={COLOR.idle} strokeWidth="1.5" />
        <text x="450" y="312" fontSize="21" fill={COLOR.ink}>demo</text>
        <rect x="430" y="364" width="610" height="54" rx="10" fill="#ffffff" stroke={T > CUES.Connect + 0.6 ? COLOR.blue : COLOR.idle} strokeWidth={T > CUES.Connect + 0.6 ? 3 : 1.5} />
        {Array.from({ length: passwordLength }, (_, index) => <circle key={index} cx={457 + index * 19} cy="391" r="5.5" fill={COLOR.ink} />)}
      </g>
      <g opacity={T >= click ? 1 : form}>
        <rect {...button} rx="12" fill={isPressed ? '#1747ad' : COLOR.blue} />
        <text x="735" y="507" textAnchor="middle" fontSize="22" fontWeight="650" fill="#ffffff" opacity={1 - progress(T, click, click + 0.2, MOTION.draw)}>连接 VPN</text>
      </g>
      <g opacity={bannerText}>
        <text x="62" y="120" fontSize="34" fontWeight="700" fill="#ffffff">研发网</text>
        <g transform={`translate(230 109) scale(${connected})`}>
          <rect x="-48" y="-17" width="108" height="34" rx="17" fill="#ffffff" opacity="0.2" />
          <circle cx="-30" r="5.5" fill="#ffffff" />
          <text x="-17" y="6.5" fontSize="18" fontWeight="600" fill="#ffffff">已连接</text>
        </g>
        <text className="mono" x="62" y="157" fontSize="18" fill="#d5e2ff">vpn.example.org:443</text>
        <text x="1056" y="106" textAnchor="end" fontSize="17" fill="#d5e2ff">连接时长</text>
        <text className="num" x="1056" y="150" textAnchor="end" fontSize="36" fontWeight="700" fill="#ffffff">00:00:{String(seconds).padStart(2, '0')}</text>
      </g>
      <rect x="32" y="212" width="1056" height="476" rx="16" fill="#ffffff" stroke="#dbe2ec" strokeWidth="1.5" opacity={progress(T, click + 0.9, click + 1.4, MOTION.enter)} />
    </g>
  );
}

function amountText(bytes) {
  const megabytes = bytes / 1048576;
  return megabytes < 1 ? `${Math.floor(bytes / 1024)} KB` : `${megabytes.toFixed(1)} MB`;
}

function Lane({ T, y, thickness, color, reveal, direction, scope }) {
  const { laneStart, laneEnd } = MAP;
  const length = (laneEnd - laneStart) * reveal;
  const offset = ((T * 72 * direction) % 24 + 24) % 24;
  return (
    <g>
      <rect x={laneStart} y={y - thickness / 2} width={length} height={thickness} fill={color} />
      <clipPath id={`${scope}-lane${y}`}><rect x={laneStart} y={y - 10} width={length} height="20" /></clipPath>
      <g clipPath={`url(#${scope}-lane${y})`}>
        {Array.from({ length: 18 }, (_, index) => <rect key={index} x={laneStart - 24 + index * 24 + offset} y={y - 2} width="10" height="4" rx="2" fill="#ffffff" />)}
      </g>
    </g>
  );
}

function RouteMap({ T, CUES, scope }) {
  const outsideWindow = progress(T, CUES.Split + 0.4, CUES.Split + 0.9, MOTION.enter);
  const start = CUES.Connect + 3.1;
  const disconnect = CUES.Split + 3.6;
  const retract = 1 - progress(T, disconnect, disconnect + 0.8, MOTION.draw);
  const node = progress(T, start, start + 0.5, MOTION.pop);
  const lane = progress(T, start + 0.4, start + 1.0, MOTION.draw) * retract;
  const flow = Math.max(0, T - CUES.Traffic);
  const download = 26000000 * Math.pow(Math.min(flow, 12) / 6, 1.7);
  const upload = 4100000 * Math.pow(Math.min(flow, 12) / 6, 1.4);
  const numbers = progress(T, CUES.Traffic, CUES.Traffic + 0.5, MOTION.enter) * (1 - progress(T, CUES.Split, CUES.Split + 0.5, MOTION.draw));
  const pulse = 1 + 0.35 * Math.sin(T * Math.PI * 2);
  const leave = 1 - progress(T, CUES.Finale - 0.1, CUES.Finale + 0.25, MOTION.draw);
  const internet = progress(T, CUES.Split + 0.7, CUES.Split + 1.4, MOTION.draw);
  const badge = ([x, y], fill, stroke) => <rect x={x - 52 * node} y={y - 52 * node} width={104 * node} height={104 * node} rx={27 * node} fill={fill} stroke={stroke} strokeWidth="2.5" />;
  return (
    <g opacity={leave}>
      <path d="M222 384 C270 250 380 196 572 196" fill="none" stroke={COLOR.outline} strokeWidth="4" strokeLinecap="round" pathLength="1" strokeDasharray="1 1" strokeDashoffset={1 - internet} opacity={internet > 0 ? 1 : 0} />
      <g opacity={internet}>
        <circle cx="626" cy="196" r="44" fill="#ffffff" stroke={COLOR.outline} strokeWidth="2.5" />
        <g fill="none" stroke={COLOR.muted} strokeWidth="3"><circle cx="626" cy="196" r="22" /><ellipse cx="626" cy="196" rx="9" ry="22" /><path d="M604 196H648" /></g>
        <text x="690" y="193" fontSize="23" fontWeight="650" fill={COLOR.ink}>互联网 Internet</text>
        <text x="690" y="219" fontSize="17" fill={COLOR.muted}>照常直连 · Direct</text>
      </g>
      {NETWORKS.map((network, index) => {
        const branch = progress(T, start + 0.95 + index * 0.09, start + 1.5 + index * 0.09, MOTION.draw) * retract;
        return (
          <g key={network}>
            <path d={`M756 440 C815 440 800 ${networkY(index)} 868 ${networkY(index)}`} fill="none" stroke={COLOR.blue} strokeWidth="3" pathLength="1" strokeDasharray="1 1" strokeDashoffset={1 - branch} opacity={branch > 0 ? 1 : 0} />
            <text className="num" x={MAP.labelX} y={networkY(index) + 7} fontSize="20" fontWeight="500" fill={COLOR.ink} opacity={progress(branch, 0.7, 1, MOTION.draw)}>{network}</text>
          </g>
        );
      })}
      <Lane scope={scope} T={T} y={420} thickness={13 + pulse * 3} color={COLOR.blue} reveal={lane} direction={-1} />
      <Lane scope={scope} T={T} y={460} thickness={10 + pulse} color={COLOR.teal} reveal={lane} direction={1} />
      <g opacity={node}>
        {badge(MAP.laptop, '#ffffff', COLOR.outline)}
        <Laptop x={190} y={441} size={64 * node + 0.01} stroke={COLOR.ink} fill="#dfe5ee" />
        <text x="190" y="526" textAnchor="middle" fontSize="20" fontWeight="650" fill={COLOR.ink}>你的电脑</text>
        <text x="190" y="551" textAnchor="middle" fontSize="17" fill={COLOR.muted} opacity={outsideWindow}>Your computer</text>
        <g opacity={mix(0.28, 1, retract)}>
          {badge(MAP.gateway, COLOR.blue, COLOR.blue)}
          <Shield x={700} y={440} size={56 * node + 0.01} body={COLOR.white} letter={COLOR.blue} />
          <text x="700" y="526" textAnchor="middle" fontSize="20" fontWeight="650" fill={COLOR.ink}>VPN 网关</text>
          <text x="700" y="551" textAnchor="middle" fontSize="17" fill={COLOR.muted} opacity={outsideWindow}>VPN gateway</text>
        </g>
      </g>
      <g textAnchor="middle" opacity={numbers}>
        <text x="445" y="316" fontSize="18" fill={COLOR.muted}>本次下载</text>
        <text className="num" x="445" y="362" fontSize="44" fontWeight="700" fill={COLOR.ink}>{amountText(download)}</text>
        <text className="num" x="445" y="390" fontSize="18" fill={COLOR.muted}>{(3.6 + pulse * 1.9).toFixed(1)} MB/s</text>
        <text x="445" y="502" fontSize="18" fill={COLOR.muted}>本次上传</text>
        <text className="num" x="445" y="548" fontSize="44" fontWeight="700" fill={COLOR.ink}>{amountText(upload)}</text>
        <text className="num" x="445" y="576" fontSize="18" fill={COLOR.muted}>{Math.round(520 + pulse * 160)} KB/s</text>
      </g>
      <InternetPackets T={T} CUES={CUES} />
    </g>
  );
}

function InternetPackets({ T, CUES }) {
  const start = CUES.Split + 1.3;
  const point = (t) => {
    const u = 1 - t;
    return [u ** 3 * 222 + 3 * u * u * t * 270 + 3 * u * t * t * 380 + t ** 3 * 572, u ** 3 * 384 + 3 * u * u * t * 250 + 3 * u * t * t * 196 + t ** 3 * 196];
  };
  const visible = progress(T, start, start + 0.4, MOTION.enter);
  return Array.from({ length: 5 }, (_, index) => {
    const along = ((T - start) * 0.55 + index / 5 + 10) % 1;
    const [x, y] = point(along);
    return <circle key={index} cx={x} cy={y} r="6.5" fill={COLOR.muted} opacity={visible * Math.sin(along * Math.PI)} />;
  });
}

function Cursor({ T, CUES }) {
  const click = CUES.Connect + 2;
  const travel = progress(T, CUES.Connect + 1.0, click - 0.12, MOTION.draw);
  const press = 1 - 0.16 * Math.max(0, 1 - Math.abs(T - click) / 0.12);
  const ripple = progress(T, click, click + 0.5, MOTION.enter);
  return (
    <g opacity={windowed(T, CUES.Connect + 0.8, click + 0.6, 0.25)}>
      <circle cx="770" cy="500" r={ripple * 90} fill="none" stroke="#ffffff" strokeWidth={mix(8, 0, ripple)} opacity={T > click ? 1 : 0} />
      <path d="M0 0V34L9 26L15 40L22 37L16 23H28Z" fill={COLOR.ink} stroke="#ffffff" strokeWidth="2.5" strokeLinejoin="round" transform={`translate(${mix(1010, 770, travel)} ${mix(650, 500, travel) - Math.sin(travel * Math.PI) * 40}) scale(${press})`} />
    </g>
  );
}

function Caption({ T, from, to, english, children }) {
  const shown = windowed(T, from, to);
  return (
    <g textAnchor="middle" opacity={shown} transform={`translate(0 ${mix(26, 0, progress(T, from, from + 0.5, MOTION.enter))})`}>
      <text x="960" y="1003" fontSize="44" fontWeight="700" letterSpacing="1" fill={COLOR.ink}>{children}</text>
      <text x="960" y="1051" fontSize="31" fontWeight="500" fill={COLOR.muted}>{english}</text>
    </g>
  );
}

function Finale({ T, CUES }) {
  const start = CUES.Finale;
  const platforms = ['Mac · Apple Silicon', 'Mac · Intel', 'Windows x64'];
  const address = progress(T, start + 1.4, start + 2.0, MOTION.enter);
  return (
    <g>
      {platforms.map((platform, index) => {
        const shown = progress(T, start + 0.8 + index * 0.16, start + 1.3 + index * 0.16, MOTION.pop);
        return (
          <g key={platform} opacity={Math.min(1, shown)} transform={`translate(${620 + index * 340} ${640 + mix(40, 0, shown)})`}>
            <rect x="-155" y="-38" width="310" height="76" rx="38" fill="#ffffff" opacity="0.16" />
            <text y="10" textAnchor="middle" fontSize="29" fontWeight="600" fill="#ffffff">{platform}</text>
          </g>
        );
      })}
      <g opacity={address} transform={`translate(0 ${mix(30, 0, address) + Math.sin(T * 2) * 2})`}>
        <text className="mono" x="960" y="806" textAnchor="middle" fontSize="50" fontWeight="600" fill="#ffffff">github.com/OpenFabrica/zvpn</text>
        <text x="960" y="872" textAnchor="middle" fontSize="32" fill="#d5e2ff">开源 · 免费下载　Open source · Free download</text>
      </g>
    </g>
  );
}

function Cover({ T, CUES }) {
  const closing = progress(T, CUES.Gap - 0.4, CUES.Gap + 0.2, MOTION.draw);
  const connectedMoment = CUES.Split - 2.6 + T;
  const zoom = 0.87 + T * 0.008;
  return (
    <g opacity={closing < 1 ? 1 : 0}>
      <clipPath id="cover-opening"><circle cx="905" cy="555" r={mix(1250, 0, closing)} /></clipPath>
      <g clipPath="url(#cover-opening)">
        <rect width="1920" height="1080" fill={COLOR.blue} />
        <Shield x={186} y={332} size={210} body={COLOR.white} letter={COLOR.blue} />
        <text x="292" y="394" fontSize="172" fontWeight="800" fill="#ffffff">ZVPN</text>
        <text x="98" y="556" fontSize="56" fontWeight="700" fill="#ffffff">开源的原生 UniVPN 客户端</text>
        <text x="98" y="624" fontSize="42" fontWeight="500" fill="#d5e2ff">Open-source native UniVPN client</text>
        {['macOS', 'Windows'].map((platform, index) => (
          <g key={platform} transform={`translate(${98 + index * 220} 694)`}>
            <rect width="200" height="72" rx="36" fill="#ffffff" opacity="0.18" />
            <text x="100" y="47" textAnchor="middle" fontSize="33" fontWeight="600" fill="#ffffff">{platform}</text>
          </g>
        ))}
        <g transform={`translate(${1360 - 560 * zoom} ${540 - 360 * zoom}) scale(${zoom})`}>
          <AppWindow scope="cover" T={connectedMoment} CUES={CUES} />
          <RouteMap scope="cover" T={connectedMoment} CUES={CUES} />
        </g>
      </g>
    </g>
  );
}

function Piece() {
  const { T, CUES } = useComposition();
  const camera = cameraAt(T - CUES.Gap);
  const inWorld = `translate(${camera.x} ${camera.y}) scale(${camera.scale})`;
  return (
    <svg width="1920" height="1080" viewBox="0 0 1920 1080" style={{ position: 'absolute', inset: 0 }}>
      <Backdrop T={T} CUES={CUES} />
      <OpeningGap T={T} CUES={CUES} />
      <Headline T={T} from={CUES.Gap + 0.25} to={CUES.Gap + 2.1} english="Your company network is over there.">公司内网，在那一头。</Headline>
      <Headline T={T} from={CUES.Gap + 2.1} to={CUES.Gap + 4.6} english="Do you have to keep the official client running?">想进去，得一直开着官方客户端？</Headline>
      <g transform={inWorld} opacity={T < CUES.Profiles ? 0 : 1}>
        <AppWindow scope="story" T={T} CUES={CUES} />
        <RouteMap scope="story" T={T} CUES={CUES} />
        <Cursor T={T} CUES={CUES} />
      </g>
      <ProfileFile T={T} CUES={CUES} />
      <FlyingValues T={T} CUES={CUES} camera={camera} />
      <Caption T={T} from={CUES.Profiles + 0.7} to={CUES.Connect - 0.1} english="Reads your existing UniVPN profiles">直接读取已有的 UniVPN 配置</Caption>
      <Caption T={T} from={CUES.Connect + 0.1} to={CUES.Traffic - 0.1} english="Enter your password and connect in one click">输入密码，点一下就连上</Caption>
      <Caption T={T} from={CUES.Traffic + 0.2} to={CUES.Split - 0.1} english="See how much traffic this connection used">这次连接用了多少流量，一眼看清</Caption>
      <Caption T={T} from={CUES.Split + 0.4} to={CUES.Split + 3.4} english="Only private networks use the tunnel. Other traffic stays direct.">只分流内网，其他流量照常直连</Caption>
      <Caption T={T} from={CUES.Split + 3.6} to={CUES.Finale} english="Disconnect, and the routes are removed">断开后，路由一起消失</Caption>
      <Brand T={T} CUES={CUES} />
      <Finale T={T} CUES={CUES} />
      <Cover T={T} CUES={CUES} />
    </svg>
  );
}

function Promo() {
  const [tweaks, setTweak] = useTweaks(window.TWEAK_DEFAULTS);
  return (
    <>
      <CompositionStage width={1920} height={1080} scenes={window.OM_SCENES} playback={window.OM_PLAYBACK} bg={COLOR.night}><Piece /></CompositionStage>
      <TweaksPanel><TweakToggle label="Motion editor" value={tweaks.motionEditor} onChange={(value) => setTweak('motionEditor', value)} /></TweaksPanel>
    </>
  );
}

ReactDOM.createRoot(document.getElementById('root')).render(<Promo />);
