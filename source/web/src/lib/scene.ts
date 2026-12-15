// Latar 3D meja kerja (Three.js): pegunungan siang dan pantai malam dengan tenda serta api unggun.
// Dimuat dengan import dinamis dari EmptyBg.svelte supaya tidak membebani halaman lain.
import {
	AdditiveBlending, AmbientLight, BufferAttribute, BufferGeometry, Color, ConeGeometry, CylinderGeometry, DirectionalLight, DodecahedronGeometry, DoubleSide, Fog, Group,
	HemisphereLight, InstancedMesh, Mesh, MeshBasicMaterial, MeshStandardMaterial, Object3D, PerspectiveCamera, PlaneGeometry, PointLight, Points, Scene, ShaderMaterial, Vector2, Vector3, WebGLRenderer
} from 'three';

const NOISE = `
float hash(vec2 p){ p=fract(p*vec2(123.34,456.21)); p+=dot(p,p+45.32); return fract(p.x*p.y); }
float noise(vec2 p){ vec2 i=floor(p),f=fract(p); f=f*f*(3.-2.*f);
	return mix(mix(hash(i),hash(i+vec2(1,0)),f.x),mix(hash(i+vec2(0,1)),hash(i+vec2(1,1)),f.x),f.y); }
float fbm(vec2 p){ float v=0.,a=.5; for(int i=0;i<5;i++){ v+=a*noise(p); p=mat2(1.6,1.2,-1.2,1.6)*p; a*=.5; } return v; }`;

const SKY_VERT = `varying vec2 vUv; void main(){ vUv=uv; gl_Position=vec4(position.xy*2.,1.,1.); }`;

const DAY_SKY = `precision highp float; varying vec2 vUv; uniform float uTime,uAspect,uHor; ${NOISE}
void main(){
	float h=clamp((vUv.y-uHor)/(1.-uHor),0.,1.);
	vec3 c=mix(vec3(.99,.94,.85),vec3(.66,.84,.95),smoothstep(0.,.35,h)); c=mix(c,vec3(.27,.56,.83),smoothstep(.3,1.,h));
	vec2 s=(vUv-vec2(.9,.76))*vec2(uAspect,1.); float d=length(s);
	c+=vec3(1.,.86,.55)*exp(-d*5.)*.42;
	float a=atan(s.y,s.x); c+=vec3(1.,.9,.65)*exp(-d*2.8)*.16*smoothstep(.35,.9,noise(vec2(a*5.,uTime*.06)));
	vec2 q=vec2((vUv.x-.5)*uAspect,1.)/(max(vUv.y-uHor,0.)+.16)*vec2(1.5,1.1)+vec2(uTime*.012,0.);
	float n=fbm(q),m=fbm(q+vec2(-.12,.1)); float cl=smoothstep(.5,.78,n)*smoothstep(.04,.25,h);
	c=mix(c,mix(vec3(.80,.87,.94),vec3(1.),clamp(.75+(n-m)*3.2,0.,1.)),cl*.92);
	c=mix(c,vec3(1.,1.,.96),smoothstep(.052,.04,d));
	gl_FragColor=vec4(c,1.);
}`;

const NIGHT_SKY = `precision highp float; varying vec2 vUv; uniform float uTime,uAspect,uHor; ${NOISE}
float star(vec2 p,float n,float cut){ vec2 g=floor(p*n),f=fract(p*n)-.5; float h=hash(g);
	vec2 o=vec2(hash(g+3.1),hash(g+7.7))-.5; float tw=.65+.35*sin(uTime*(1.+h*3.)+h*40.);
	return step(cut,h)*smoothstep(.12+.1*fract(h*91.),0.,length(f-o*.7))*tw; }
float meteor(vec2 p,float k){ float T=9.+k*4.,t=uTime/T+k*.37,id=floor(t),f=fract(t)*T/1.1; if(f>1.) return 0.;
	vec2 a=vec2((.25+.75*hash(vec2(id,k)))*uAspect,.82+.16*hash(vec2(k,id))), dir=normalize(vec2(-1.,-.42)), hd=a+dir*f*.75;
	vec2 r=p-hd; float along=dot(r,-dir),off=abs(dot(r,vec2(-dir.y,dir.x)));
	return step(0.,along)*smoothstep(.22,0.,along)*smoothstep(.0022,0.,off)*sin(3.1416*f)+smoothstep(.006,0.,length(r))*sin(3.1416*f); }
void main(){
	float h=clamp((vUv.y-uHor)/(1.-uHor),0.,1.); vec2 p=vUv*vec2(uAspect,1.);
	vec3 c=mix(vec3(.16,.27,.45),vec3(.05,.11,.25),smoothstep(0.,.4,h)); c=mix(c,vec3(.012,.025,.075),smoothstep(.3,1.,h));
	float band=exp(-pow((p.y-.42-p.x*.22)*3.4,2.)); c+=vec3(.16,.2,.34)*band*fbm(p*3.5+4.)*h*.9;
	float v=smoothstep(.02,.3,h);
	c+=vec3(.9,.94,1.)*(star(p,46.,.9)*1.1+star(p+9.,90.,.9)*.6+band*star(p+3.,150.,.86)*.5)*v;
	vec2 s=(vUv-vec2(.9,.77))*vec2(uAspect,1.); float d=length(s);
	c+=vec3(.55,.68,.95)*exp(-d*5.5)*.5;
	float disc=smoothstep(.052,.049,d), cr=fbm(s*30.+2.);
	c=mix(c,vec3(.95,.96,1.)*(.74+.34*smoothstep(.3,.62,cr)),disc);
	c+=vec3(.9,.95,1.)*(meteor(p,0.)+meteor(p,1.)+meteor(p,2.))*(1.-disc);
	gl_FragColor=vec4(c,1.);
}`;

const SHORE_VERT = `varying vec3 vW; void main(){ vec4 w=modelMatrix*vec4(position,1.); vW=w.xyz; gl_Position=projectionMatrix*viewMatrix*w; }`;
const SHORE = `precision highp float; varying vec3 vW; uniform float uTime,uFlick; uniform vec3 uFire; uniform vec2 uRes; ${NOISE}
void main(){
	vec2 p=vW.xz; float sx=gl_FragCoord.x/uRes.x, far=smoothstep(-18.,-90.,p.y);
	float line=-2.2+.5*sin(p.x*.28)+.3*sin(p.x*.63+1.3), swash=line+.55*sin(uTime*.55+p.x*.12)+.25*noise(vec2(p.x*1.4,uTime*.25));
	// laut
	float r=noise(vec2(p.x*1.1+uTime*.25,p.y*2.6-uTime*.5))*.6+noise(vec2(p.x*3.1-uTime*.3,p.y*6.+uTime*.6))*.4;
	vec3 sea=mix(vec3(.03,.10,.19),vec3(.05,.13,.25),r); sea=mix(sea,vec3(.15,.26,.43),far);
	float col=exp(-pow((sx-.9)*(9.+far*8.),2.)); sea+=vec3(.75,.84,1.)*col*smoothstep(.52,.8,r)*(.9-.3*far);
	sea+=vec3(.12,.17,.25)*smoothstep(.72,.95,noise(vec2(p.x*.5,p.y*1.6+uTime*.7)))*(1.-far);
	// pasir, basah di dekat air
	float g=fbm(p*1.3)*.5+hash(floor(p*70.))*.12; vec3 sand=mix(vec3(.10,.105,.14),vec3(.185,.18,.205),g);
	sand=mix(vec3(.055,.075,.115),sand,smoothstep(0.,1.3,p.y-line-.5));
	float fd=length(vW-uFire); sand+=vec3(1.,.42,.12)*(.35+g)*uFlick*1.5/(1.+fd*fd*.75);
	float k=smoothstep(-.06,.06,p.y-swash); vec3 c=mix(sea,sand,k);
	float foam=smoothstep(.3,0.,abs(p.y-swash))*(.45+.55*noise(p*5.+uTime*.3))+.5*smoothstep(.12,0.,abs(p.y-swash+1.5+.3*sin(p.x*.5+uTime*.4)))*noise(p*vec2(1.5,4.));
	c+=vec3(.62,.72,.86)*foam*.75;
	gl_FragColor=vec4(c,1.);
}`;

const FLAME = `precision highp float; varying vec2 vUv; uniform float uTime; ${NOISE}
void main(){
	float y=vUv.y,x=(vUv.x-.5)*2.; float n=fbm(vec2(x*1.7,y*2.1-uTime*1.7)),n2=noise(vec2(x*4.+9.,y*5.-uTime*3.4));
	x+=(n-.5)*1.1*y+(n2-.5)*.28*y; float w=mix(.52,.04,pow(y,.75))*(.75+.5*n);
	float b=smoothstep(w,w*.12,abs(x))*smoothstep(0.,.07,y)*smoothstep(1.,.35,y+(n2-.5)*.35);
	vec3 c=mix(vec3(.95,.18,.02),vec3(1.,.55,.08),smoothstep(.15,.6,b)); c=mix(c,vec3(1.,.93,.62),smoothstep(.62,1.,b*(1.15-y*.75)));
	gl_FragColor=vec4(c*b*1.35,b);
}`;
const UV_VERT = `varying vec2 vUv; void main(){ vUv=uv; gl_Position=projectionMatrix*modelViewMatrix*vec4(position,1.); }`;
const GLOW = `precision highp float; varying vec2 vUv; uniform float uFlick; void main(){ float d=length(vUv-.5)*2.; float a=pow(max(0.,1.-d),2.4)*.5*uFlick; gl_FragColor=vec4(vec3(1.,.45,.14)*a,a); }`;

const EMBER_VERT = `attribute float seed; uniform float uTime,uScale; varying float vA;
void main(){ float t=fract(uTime*(.16+.14*fract(seed*7.3))+seed); vec3 p=vec3((fract(seed*13.7)-.5)*.5,t*3.1,(fract(seed*5.1)-.5)*.4);
	p.x+=sin(t*9.+seed*30.)*.22*t+t*t*.5; vA=(1.-t)*smoothstep(0.,.08,t);
	vec4 m=modelViewMatrix*vec4(p,1.); gl_PointSize=uScale*(.018+.03*fract(seed*3.7))/-m.z; gl_Position=projectionMatrix*m; }`;
const EMBER = `precision highp float; varying float vA; void main(){ float d=length(gl_PointCoord-.5); gl_FragColor=vec4(vec3(1.,.55,.18)*smoothstep(.5,.1,d)*vA,1.); }`;

// Derau nilai 2D di CPU untuk bentuk gunung.
const h2 = (x: number, y: number) => { const n = Math.sin(x * 127.1 + y * 311.7) * 43758.5453; return n - Math.floor(n); };
function n2(x: number, y: number) {
	const i = Math.floor(x), j = Math.floor(y), u = x - i, v = y - j, a = u * u * (3 - 2 * u), b = v * v * (3 - 2 * v);
	return (h2(i, j) * (1 - a) + h2(i + 1, j) * a) * (1 - b) + (h2(i, j + 1) * (1 - a) + h2(i + 1, j + 1) * a) * b;
}
function ridged(x: number, y: number) {
	let v = 0, a = 0.5, w = 1;
	for (let k = 0; k < 6; k++) { const r = 1 - Math.abs(2 * n2(x, y) - 1), q = r * r * w; v += q * a; w = Math.min(1, q * 1.6); x = x * 2.03 + 5.2; y = y * 2.03 + 1.7; a *= 0.5; }
	return v;
}
const smooth = (a: number, b: number, x: number) => { const t = Math.min(1, Math.max(0, (x - a) / (b - a))); return t * t * (3 - 2 * t); };
// Lembah di depan, barisan gunung di belakang.
const height = (x: number, z: number) => n2(x * 0.09 + 3, z * 0.12) * 2.6 - 1.6 + smooth(-16, -52, z) * (ridged(x * 0.026 + 1.7, z * 0.03) * 25 - 2);

function dayScene() {
	const scene = new Scene(), camera = new PerspectiveCamera(40, 1, 0.1, 300);
	scene.fog = new Fog(0xc9dfee, 24, 118);
	const geo = new PlaneGeometry(230, 96, 260, 120).rotateX(-Math.PI / 2).translate(0, 0, -42);
	const pos = geo.attributes.position as BufferAttribute, col = new Float32Array(pos.count * 3), c = new Color(), e = 0.6;
	const grass = new Color(0x2f6a4a), meadow = new Color(0x5d8f58), rock = new Color(0x71839a), snow = new Color(0xffffff);
	for (let i = 0; i < pos.count; i++) {
		const x = pos.getX(i), z = pos.getZ(i), y = height(x, z), slope = Math.hypot(height(x + e, z) - y, height(x, z + e) - y) / e;
		pos.setY(i, y);
		c.copy(grass).lerp(meadow, n2(x * 0.2, z * 0.2)).lerp(rock, smooth(3.5, 8, y + slope * 1.5)).lerp(snow, smooth(9, 12.5, y + n2(x * 0.5, z * 0.5) * 2.5) * (1 - 0.45 * smooth(1.1, 2.4, slope)));
		c.toArray(col, i * 3);
	}
	geo.setAttribute('color', new BufferAttribute(col, 3));
	geo.computeVertexNormals();
	scene.add(new Mesh(geo, new MeshStandardMaterial({ vertexColors: true, roughness: 1 })));

	const N = 620, pines = new InstancedMesh(new ConeGeometry(0.42, 1.7, 6).translate(0, 0.8, 0), new MeshStandardMaterial({ color: 0x1f5140, roughness: 1, flatShading: true }), N), o = new Object3D();
	for (let i = 0; i < N; i++) {
		const x = (h2(i, 1) - 0.5) * 90, z = 3 - h2(i, 2) ** 1.4 * 40, k = 0.4 + h2(i, 3) * 0.7;
		o.position.set(x, height(x, z) - 0.1, z); o.scale.set(k, k * (0.9 + h2(i, 4) * 0.5), k); o.updateMatrix(); pines.setMatrixAt(i, o.matrix);
	}
	scene.add(pines);
	const sunLight = new DirectionalLight(0xfff0cf, 2.6); sunLight.position.set(40, 26, 14);
	scene.add(sunLight, new HemisphereLight(0xcfe6ff, 0x55705a, 1.5));

	const wing = new BufferGeometry().setAttribute('position', new BufferAttribute(new Float32Array([0, 0, 0.16, 0, 0, -0.16, 0.5, 0.05, -0.02, 0.5, 0.05, -0.02, 0, 0, -0.16, 1.05, -0.02, -0.2]), 3));
	const mat = new MeshBasicMaterial({ color: 0x24404f, side: DoubleSide, fog: false });
	const birds = Array.from({ length: 11 }, (_, i) => {
		const g = new Group(), l = new Mesh(wing, mat), r = new Mesh(wing, mat), side = i % 2 ? 1 : -1, row = Math.ceil(i / 2);
		l.scale.x = -1; g.add(l, r); g.scale.setScalar(0.5 + h2(i, 8) * 0.16); g.rotation.set(0.5, -1.15, 0);
		scene.add(g);
		return { g, l, r, dx: -row * 1.15 + h2(i, 5) * 0.4, dy: -row * 0.28 * side * 0.6 + h2(i, 6) * 0.3, p: h2(i, 7) * 6 };
	});
	return {
		scene, camera, sky: DAY_SKY, eye: new Vector3(0, 5.6, 15), look: new Vector3(0, 7.6, -20),
		resize() {},
		tick(t: number, aspect: number) {
			const span = 9 * aspect + 7, x = ((t * 1.3) % (span * 2)) - span;
			for (const b of birds) {
				const f = Math.sin(t * 7 + b.p) * (0.55 + 0.35 * Math.sin(t * 0.8 + b.p)); // mengepak, sesekali melayang
				b.l.rotation.z = -f; b.r.rotation.z = f;
				b.g.position.set(x + b.dx, 12.4 + b.dy + Math.sin(t * 0.35) * 0.8 + Math.sin(t * 1.3 + b.p) * 0.08, -9);
			}
		}
	};
}

function tent() {
	const g = new Group(), W = 1.15, H = 1.62, L = 2.5, G = 0.42;
	const tri = (...v: number[]) => { const b = new BufferGeometry().setAttribute('position', new BufferAttribute(new Float32Array(v), 3)); b.computeVertexNormals(); return b; };
	const cloth = new MeshStandardMaterial({ color: 0xc9793c, roughness: 0.95, side: DoubleSide, emissive: 0x3a1705, emissiveIntensity: 0.55 });
	const flap = new MeshStandardMaterial({ color: 0xdd9450, roughness: 0.95, side: DoubleSide, emissive: 0x4a2008, emissiveIntensity: 0.6 });
	g.add(new Mesh(tri(-W, 0, 0, 0, H, 0, 0, H, -L, -W, 0, 0, 0, H, -L, -W, 0, -L), cloth), new Mesh(tri(W, 0, 0, 0, H, -L, 0, H, 0, W, 0, 0, W, 0, -L, 0, H, -L), cloth), new Mesh(tri(-W, 0, -L, 0, H, -L, W, 0, -L), cloth));
	// Pintu terbuka: dua lembar kain tersingkap, cahaya lentera di dalam.
	g.add(new Mesh(tri(0, H, 0.01, -W, 0, 0.01, -G, 0, 0.16), flap), new Mesh(tri(0, H, 0.01, G, 0, 0.16, W, 0, 0.01), flap));
	g.add(new Mesh(tri(-W * 0.9, 0.01, -0.5, W * 0.9, 0.01, -0.5, 0, H * 0.9, -0.5), new MeshBasicMaterial({ color: 0xf3a64e })));
	const wood = new MeshStandardMaterial({ color: 0x4a3220, roughness: 1 });
	for (const z of [0.02, -L]) { const p = new Mesh(new CylinderGeometry(0.025, 0.025, H + 0.22, 6), wood); p.position.set(0, (H + 0.22) / 2, z); g.add(p); }
	for (const [x, z] of [[-1.75, 0.35], [1.75, 0.35], [-1.75, -L - 0.2], [1.75, -L - 0.2]]) {
		const a = new Vector3(x * 0.36, H * 0.68, z > 0 ? 0 : -L), b = new Vector3(x, 0, z), rope = new Mesh(new CylinderGeometry(0.008, 0.008, a.distanceTo(b), 4), wood);
		rope.position.copy(a).add(b).multiplyScalar(0.5); rope.quaternion.setFromUnitVectors(new Vector3(0, 1, 0), b.sub(a).normalize()); g.add(rope);
	}
	return g;
}

function nightScene() {
	const scene = new Scene(), camera = new PerspectiveCamera(45, 1, 0.1, 300), fire = new Vector3(), uFlick = { value: 1 }, uTime = { value: 0 }, uRes = { value: new Vector2(1, 1) }, uScale = { value: 600 };
	scene.add(new Mesh(new PlaneGeometry(260, 150).rotateX(-Math.PI / 2).translate(0, 0, -64), new ShaderMaterial({ vertexShader: SHORE_VERT, fragmentShader: SHORE, uniforms: { uTime, uFlick, uRes, uFire: { value: fire } } })));
	const moon = new DirectionalLight(0x9fbcff, 0.75); moon.position.set(14, 12, 2);
	scene.add(moon, new AmbientLight(0x33466e, 1.3));

	const camp = tent(); camp.rotation.y = 0.5; scene.add(camp);
	const pit = new Group(), bark = new MeshStandardMaterial({ color: 0x5a3a22, roughness: 1, emissive: 0x611c04, emissiveIntensity: 0.5 }), stone = new MeshStandardMaterial({ color: 0x6d6f78, roughness: 1, flatShading: true });
	for (let i = 0; i < 5; i++) { const a = (i / 5) * Math.PI * 2, l = new Mesh(new CylinderGeometry(0.055, 0.075, 0.95, 7), bark); l.position.set(Math.cos(a) * 0.2, 0.2, Math.sin(a) * 0.2); l.rotation.set(Math.sin(a) * -0.95, 0, Math.cos(a) * 0.95); pit.add(l); }
	for (let i = 0; i < 11; i++) { const a = (i / 11) * Math.PI * 2, s = new Mesh(new DodecahedronGeometry(0.11 + h2(i, 9) * 0.05), stone); s.position.set(Math.cos(a) * 0.58, 0.05, Math.sin(a) * 0.5); s.rotation.set(i, i * 2, i); pit.add(s); }
	const add = { transparent: true, depthWrite: false, blending: AdditiveBlending };
	const flame = new Mesh(new PlaneGeometry(1.25, 1.75).translate(0, 0.9, 0), new ShaderMaterial({ vertexShader: UV_VERT, fragmentShader: FLAME, uniforms: { uTime }, ...add }));
	const glow = new Mesh(new PlaneGeometry(5.4, 5.4).translate(0, 0.7, -0.15), new ShaderMaterial({ vertexShader: UV_VERT, fragmentShader: GLOW, uniforms: { uFlick }, ...add, depthTest: false }));
	const eg = new BufferGeometry(), seeds = Float32Array.from({ length: 46 }, (_, i) => h2(i, 21));
	eg.setAttribute('position', new BufferAttribute(new Float32Array(46 * 3), 3)); eg.setAttribute('seed', new BufferAttribute(seeds, 1));
	const embers = new Points(eg, new ShaderMaterial({ vertexShader: EMBER_VERT, fragmentShader: EMBER, uniforms: { uTime, uScale }, ...add })); embers.frustumCulled = false; embers.position.y = 0.4;
	const light = new PointLight(0xff8136, 20, 16, 1.7); light.position.set(0, 0.85, 0.35);
	pit.add(glow, flame, embers, light); scene.add(pit);
	return {
		scene, camera, sky: NIGHT_SKY, eye: new Vector3(0, 2.1, 9), look: new Vector3(0, 2.75, -10),
		resize(aspect: number, w: number, hgt: number) {
			// Tenda dan api di tepi kiri supaya tidak tertutup jendela di tengah.
			camp.position.set(-3.15 * aspect * 0.8, 0, 1.5); pit.position.set(-2.45 * aspect * 0.66, 0, 3.1); fire.copy(pit.position).setY(0.5);
			uRes.value.set(w, hgt); uScale.value = hgt * 1.2;
		},
		tick(t: number) { uTime.value = t; uFlick.value = 0.85 + 0.16 * Math.sin(t * 9.1) * Math.sin(t * 5.3 + 1) + 0.1 * n2(t * 7, 3); light.intensity = 20 * uFlick.value; }
	};
}

export function createScene(canvas: HTMLCanvasElement, opts: { dark: () => boolean; paused: () => boolean }) {
	const gl = new WebGLRenderer({ canvas, antialias: true, powerPreference: 'low-power' });
	gl.autoClear = false;
	gl.setPixelRatio(Math.min(devicePixelRatio, 1.5));
	const still = matchMedia('(prefers-reduced-motion: reduce)').matches, worlds: Record<string, ReturnType<typeof make>> = {}, mouse = new Vector2(), drift = new Vector2(), v = new Vector3();
	function make(dark: boolean) {
		const w = dark ? nightScene() : dayScene(), u = { uTime: { value: 0 }, uAspect: { value: 1 }, uHor: { value: 0.5 } };
		const sky = new Mesh(new PlaneGeometry(1, 1), new ShaderMaterial({ vertexShader: SKY_VERT, fragmentShader: w.sky, uniforms: u, depthTest: false, depthWrite: false }));
		sky.frustumCulled = false; sky.renderOrder = -1; w.scene.add(sky);
		return { ...w, u };
	}
	let width = 0, height = 0, raf = 0, last = -1, shown = '', alive = true;
	function frame(ms: number) {
		if (!alive) return;
		raf = requestAnimationFrame(frame);
		const key = opts.dark() ? 'n' : 'd', w = canvas.clientWidth, h = canvas.clientHeight, fresh = key !== shown || w !== width || h !== height;
		// 30 gambar per detik cukup; berhenti saat tertutup jendela penuh atau pengguna mematikan animasi.
		if (!w || !h || (!fresh && (opts.paused() || still || ms - last < 32))) return;
		last = ms; shown = key;
		const s = (worlds[key] ??= make(key === 'n')), t = 20 + ms / 1000, aspect = w / h;
		if (w !== width || h !== height) { gl.setSize(w, h, false); width = w; height = h; }
		s.camera.aspect = aspect; s.camera.updateProjectionMatrix();
		s.resize(aspect, gl.domElement.width, gl.domElement.height);
		drift.lerp(mouse, 0.04);
		s.camera.position.set(s.eye.x + drift.x * 0.35, s.eye.y - drift.y * 0.15, s.eye.z);
		s.camera.lookAt(s.look); s.camera.updateMatrixWorld();
		s.u.uTime.value = t; s.u.uAspect.value = aspect; s.u.uHor.value = v.set(0, s.camera.position.y, -1000).project(s.camera).y * 0.5 + 0.5;
		s.tick(t, aspect);
		gl.clear(); gl.render(s.scene, s.camera);
	}
	const move = (e: PointerEvent) => mouse.set((e.clientX / innerWidth) * 2 - 1, (e.clientY / innerHeight) * 2 - 1);
	window.addEventListener('pointermove', move);
	raf = requestAnimationFrame(frame);
	return () => {
		alive = false; cancelAnimationFrame(raf); window.removeEventListener('pointermove', move);
		for (const s of Object.values(worlds)) s.scene.traverse((o) => { const m = o as Mesh; m.geometry?.dispose(); (Array.isArray(m.material) ? m.material : [m.material]).forEach((x) => x?.dispose()); });
		gl.dispose();
	};
}
