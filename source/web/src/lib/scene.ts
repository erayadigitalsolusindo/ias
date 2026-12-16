// Latar 3D meja kerja (Three.js): pantai dengan tenda; siang ada orang bekerja di laptop, malam ada api unggun.
// Dimuat dengan import dinamis dari EmptyBg.svelte supaya tidak membebani halaman lain.
import {
	AdditiveBlending, AmbientLight, BoxGeometry, BufferAttribute, BufferGeometry, CapsuleGeometry, CircleGeometry, CylinderGeometry, DirectionalLight, DodecahedronGeometry, DoubleSide, Group,
	HemisphereLight, Mesh, MeshBasicMaterial, MeshStandardMaterial, PerspectiveCamera, PlaneGeometry, PointLight, Points, Scene, ShaderMaterial, ShadowMaterial, SphereGeometry, Vector2, Vector3, WebGLRenderer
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
	float n=fbm(q),m=fbm(q+vec2(-.12,.1)); float cl=smoothstep(.45,.72,n)*smoothstep(.04,.25,h);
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
const SHORE = `precision highp float; varying vec3 vW; uniform float uTime,uFlick,uDay; uniform vec3 uFire; uniform vec2 uRes; ${NOISE}
void main(){
	vec2 p=vW.xz; float sx=gl_FragCoord.x/uRes.x, far=smoothstep(-18.,-90.,p.y);
	float line=-2.2+.5*sin(p.x*.28)+.3*sin(p.x*.63+1.3), swash=line+.55*sin(uTime*.55+p.x*.12)+.25*noise(vec2(p.x*1.4,uTime*.25));
	// laut
	float r=noise(vec2(p.x*1.1+uTime*.25,p.y*2.6-uTime*.5))*.6+noise(vec2(p.x*3.1-uTime*.3,p.y*6.+uTime*.6))*.4;
	vec3 sea=mix(vec3(.03,.10,.19),vec3(.05,.13,.25),r); sea=mix(sea,vec3(.15,.26,.43),far);
	vec3 daySea=mix(mix(vec3(.05,.40,.58),vec3(.11,.52,.68),r),vec3(.42,.80,.78),smoothstep(-7.,0.,p.y-line)*.8); daySea=mix(daySea,vec3(.22,.53,.76),far);
	sea=mix(sea,daySea,uDay);
	float col=exp(-pow((sx-.9)*(9.+far*8.),2.)); sea+=vec3(.75,.84,1.)*col*smoothstep(.52,.8,r)*(.9-.3*far);
	sea+=vec3(.12,.17,.25)*smoothstep(.72,.95,noise(vec2(p.x*.5,p.y*1.6+uTime*.7)))*(1.-far);
	// pasir, basah di dekat air
	float g=fbm(p*1.3)*.5+hash(floor(p*70.))*.12; vec3 sand=mix(vec3(.10,.105,.14),vec3(.185,.18,.205),g);
	sand=mix(sand,mix(vec3(.80,.69,.50),vec3(.96,.88,.71),g*1.5),uDay);
	sand=mix(mix(vec3(.055,.075,.115),vec3(.64,.54,.39),uDay),sand,smoothstep(0.,1.3,p.y-line-.5));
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

// Derau nilai 2D di CPU untuk variasi batu dan kedip api.
const h2 = (x: number, y: number) => { const n = Math.sin(x * 127.1 + y * 311.7) * 43758.5453; return n - Math.floor(n); };
function n2(x: number, y: number) {
	const i = Math.floor(x), j = Math.floor(y), u = x - i, v = y - j, a = u * u * (3 - 2 * u), b = v * v * (3 - 2 * v);
	return (h2(i, j) * (1 - a) + h2(i + 1, j) * a) * (1 - b) + (h2(i, j + 1) * (1 - a) + h2(i + 1, j + 1) * a) * b;
}
const smooth = (a: number, b: number, x: number) => { const t = Math.min(1, Math.max(0, (x - a) / (b - a))); return t * t * (3 - 2 * t); };

function tent(dark: boolean) {
	const g = new Group(), W = 1.15, H = 1.62, L = 2.5, G = 0.42;
	const tri = (...v: number[]) => { const b = new BufferGeometry().setAttribute('position', new BufferAttribute(new Float32Array(v), 3)); b.computeVertexNormals(); return b; };
	const cloth = new MeshStandardMaterial({ color: 0xc9793c, roughness: 0.95, side: DoubleSide, emissive: 0x3a1705, emissiveIntensity: dark ? 0.55 : 0 });
	const flap = new MeshStandardMaterial({ color: 0xdd9450, roughness: 0.95, side: DoubleSide, emissive: 0x4a2008, emissiveIntensity: dark ? 0.6 : 0 });
	g.add(new Mesh(tri(-W, 0, 0, 0, H, 0, 0, H, -L, -W, 0, 0, 0, H, -L, -W, 0, -L), cloth), new Mesh(tri(W, 0, 0, 0, H, -L, 0, H, 0, W, 0, 0, W, 0, -L, 0, H, -L), cloth), new Mesh(tri(-W, 0, -L, 0, H, -L, W, 0, -L), cloth));
	// Pintu terbuka: dua lembar kain tersingkap, cahaya lentera di dalam saat malam.
	g.add(new Mesh(tri(0, H, 0.01, -W, 0, 0.01, -G, 0, 0.16), flap), new Mesh(tri(0, H, 0.01, G, 0, 0.16, W, 0, 0.01), flap));
	g.add(new Mesh(tri(-W * 0.9, 0.01, -0.5, W * 0.9, 0.01, -0.5, 0, H * 0.9, -0.5), new MeshBasicMaterial({ color: dark ? 0xf3a64e : 0x5b351c })));
	const wood = new MeshStandardMaterial({ color: 0x4a3220, roughness: 1 });
	for (const z of [0.02, -L]) { const p = new Mesh(new CylinderGeometry(0.025, 0.025, H + 0.22, 6), wood); p.position.set(0, (H + 0.22) / 2, z); g.add(p); }
	for (const [x, z] of [[-1.75, 0.35], [1.75, 0.35], [-1.75, -L - 0.2], [1.75, -L - 0.2]]) {
		const a = new Vector3(x * 0.36, H * 0.68, z > 0 ? 0 : -L), b = new Vector3(x, 0, z), rope = new Mesh(new CylinderGeometry(0.008, 0.008, a.distanceTo(b), 4), wood);
		rope.position.copy(a).add(b).multiplyScalar(0.5); rope.quaternion.setFromUnitVectors(new Vector3(0, 1, 0), b.sub(a).normalize()); g.add(rope);
	}
	return g;
}

// Orang duduk di kursi lipat menghadap +z, mengetik di laptop di atas meja kecil.
function worker() {
	const g = new Group(), mat = (color: number) => new MeshStandardMaterial({ color, roughness: 0.9, side: DoubleSide });
	const skin = mat(0xb97c55), shirt = mat(0xf4f1ea), pants = mat(0x2f4a68), hair = mat(0x2a1c15), straw = mat(0xdcb873), wood = mat(0x9a6b42), canvas = mat(0x2e7d78), metal = mat(0xb9c0c8), dark = mat(0x30353c);
	const box = (w: number, h: number, d: number, m: MeshStandardMaterial, x: number, y: number, z: number, rx = 0) => { const b = new Mesh(new BoxGeometry(w, h, d), m); b.position.set(x, y, z); b.rotation.x = rx; return b; };
	const limb = (a: Vector3, b: Vector3, r: number, m: MeshStandardMaterial) => {
		const l = new Mesh(new CapsuleGeometry(r, a.distanceTo(b), 4, 10), m);
		l.position.copy(a).add(b).multiplyScalar(0.5); l.quaternion.setFromUnitVectors(new Vector3(0, 1, 0), b.clone().sub(a).normalize()); return l;
	};
	const p = (x: number, y: number, z: number) => new Vector3(x, y, z);
	g.add(box(0.52, 0.03, 0.46, canvas, 0, 0.4, 0.02), box(0.52, 0.5, 0.03, canvas, 0, 0.7, -0.26, -0.18));
	g.add(box(0.78, 0.03, 0.46, wood, 0, 0.64, 0.64));
	g.add(box(0.36, 0.018, 0.25, metal, 0, 0.665, 0.6), box(0.3, 0.004, 0.11, dark, 0, 0.676, 0.63), box(0.36, 0.25, 0.012, metal, 0, 0.785, 0.765, 0.3));
	const screen = new Mesh(new PlaneGeometry(0.33, 0.22), new MeshBasicMaterial({ color: 0xd9efff })); screen.position.set(0, 0.784, 0.757); screen.rotation.set(-0.3, Math.PI, 0, 'YXZ'); g.add(screen);
	for (const s of [-1, 1]) {
		g.add(limb(p(s * 0.25, 0.02, -0.22), p(s * 0.25, 0.4, 0.22), 0.014, dark), limb(p(s * 0.25, 0.02, 0.22), p(s * 0.25, 0.94, -0.31), 0.014, dark));
		g.add(limb(p(s * 0.34, 0.02, 0.46), p(s * 0.34, 0.62, 0.82), 0.014, wood), limb(p(s * 0.34, 0.02, 0.82), p(s * 0.34, 0.62, 0.46), 0.014, wood));
		g.add(limb(p(s * 0.09, 0.5, -0.04), p(s * 0.12, 0.5, 0.4), 0.075, pants), limb(p(s * 0.12, 0.49, 0.41), p(s * 0.13, 0.12, 0.5), 0.055, pants), limb(p(s * 0.13, 0.04, 0.47), p(s * 0.14, 0.04, 0.6), 0.042, skin));
		g.add(limb(p(s * 0.18, 0.96, -0.08), p(s * 0.25, 0.75, 0.12), 0.052, shirt));
	}
	g.add(limb(p(0, 0.55, -0.07), p(0, 0.9, -0.09), 0.16, shirt), limb(p(0, 1.04, -0.07), p(0, 1.14, -0.05), 0.048, skin));
	const arms = [-1, 1].map((s) => { const a = new Group(); a.position.set(s * 0.25, 0.75, 0.12); a.add(limb(p(0, 0, 0), p(s * -0.16, -0.03, 0.4), 0.036, skin), limb(p(s * -0.16, -0.03, 0.4), p(s * -0.17, -0.04, 0.48), 0.03, skin)); g.add(a); return a; });
	const head = new Group(), face = new Mesh(new SphereGeometry(0.12, 20, 16), skin), back = new Mesh(new SphereGeometry(0.127, 20, 16), hair);
	face.scale.set(0.92, 1.12, 1); back.position.set(0, 0.025, -0.022); back.scale.set(0.95, 1.08, 0.98);
	const nose = new Mesh(new SphereGeometry(0.018, 8, 8), skin); nose.position.set(0, -0.01, 0.122);
	const brim = new Mesh(new CylinderGeometry(0.25, 0.27, 0.014, 28), straw), crown = new Mesh(new CylinderGeometry(0.105, 0.135, 0.12, 24), straw), band = new Mesh(new CylinderGeometry(0.133, 0.138, 0.03, 24), canvas);
	brim.position.y = 0.08; crown.position.y = 0.145; band.position.y = 0.1;
	head.add(face, back, nose, brim, crown, band); head.position.set(0, 1.25, -0.01); g.add(head);
	return {
		g,
		tick(t: number) {
			arms.forEach((a, i) => { a.rotation.x = 0.03 * Math.sin(t * 11 + i * 2.1) * smooth(-0.5, 0.2, Math.sin(t * 0.7)); }); // mengetik, sesekali berhenti membaca
			head.rotation.set(0.24 + 0.03 * Math.sin(t * 0.9), 0.1 * Math.sin(t * 0.45), 0);
		}
	};
}

function beachScene(dark: boolean) {
	const scene = new Scene(), camera = new PerspectiveCamera(45, 1, 0.1, 300), fire = new Vector3(), uFlick = { value: dark ? 1 : 0 }, uTime = { value: 0 }, uRes = { value: new Vector2(1, 1) }, uScale = { value: 600 };
	scene.add(new Mesh(new PlaneGeometry(260, 150).rotateX(-Math.PI / 2).translate(0, 0, -64), new ShaderMaterial({ vertexShader: SHORE_VERT, fragmentShader: SHORE, uniforms: { uTime, uFlick, uRes, uDay: { value: dark ? 0 : 1 }, uFire: { value: fire } } })));
	const sun = new DirectionalLight(dark ? 0x9fbcff : 0xfff0d2, dark ? 0.75 : 3), sunDir = new Vector3(14, 12, 2); sun.position.copy(sunDir);
	scene.add(sun, sun.target, dark ? new AmbientLight(0x33466e, 1.3) : new HemisphereLight(0xd6ecff, 0xe0c695, 1.7));

	const camp = tent(dark); camp.rotation.y = 0.5; scene.add(camp);
	const pit = new Group(), bark = new MeshStandardMaterial({ color: dark ? 0x5a3a22 : 0x3b332e, roughness: 1, emissive: 0x611c04, emissiveIntensity: dark ? 0.5 : 0 }), stone = new MeshStandardMaterial({ color: 0x6d6f78, roughness: 1, flatShading: true });
	for (let i = 0; i < 5; i++) { const a = (i / 5) * Math.PI * 2, l = new Mesh(new CylinderGeometry(0.055, 0.075, 0.95, 7), bark); l.position.set(Math.cos(a) * 0.2, 0.2, Math.sin(a) * 0.2); l.rotation.set(Math.sin(a) * -0.95, 0, Math.cos(a) * 0.95); pit.add(l); }
	for (let i = 0; i < 11; i++) { const a = (i / 11) * Math.PI * 2, s = new Mesh(new DodecahedronGeometry(0.11 + h2(i, 9) * 0.05), stone); s.position.set(Math.cos(a) * 0.58, 0.05, Math.sin(a) * 0.5); s.rotation.set(i, i * 2, i); pit.add(s); }
	scene.add(pit);
	let light: PointLight | undefined, person: ReturnType<typeof worker> | undefined;
	if (dark) {
		const add = { transparent: true, depthWrite: false, blending: AdditiveBlending };
		const flame = new Mesh(new PlaneGeometry(1.25, 1.75).translate(0, 0.9, 0), new ShaderMaterial({ vertexShader: UV_VERT, fragmentShader: FLAME, uniforms: { uTime }, ...add }));
		const glow = new Mesh(new PlaneGeometry(5.4, 5.4).translate(0, 0.7, -0.15), new ShaderMaterial({ vertexShader: UV_VERT, fragmentShader: GLOW, uniforms: { uFlick }, ...add, depthTest: false }));
		const eg = new BufferGeometry(), seeds = Float32Array.from({ length: 46 }, (_, i) => h2(i, 21));
		eg.setAttribute('position', new BufferAttribute(new Float32Array(46 * 3), 3)); eg.setAttribute('seed', new BufferAttribute(seeds, 1));
		const embers = new Points(eg, new ShaderMaterial({ vertexShader: EMBER_VERT, fragmentShader: EMBER, uniforms: { uTime, uScale }, ...add })); embers.frustumCulled = false; embers.position.y = 0.4;
		light = new PointLight(0xff8136, 20, 16, 1.7); light.position.set(0, 0.85, 0.35);
		pit.add(glow, flame, embers, light);
	} else {
		const ash = new Mesh(new CircleGeometry(0.46, 24).rotateX(-Math.PI / 2), new MeshStandardMaterial({ color: 0x77706a, roughness: 1 })); ash.position.y = 0.015; pit.add(ash);
		person = worker(); person.g.rotation.y = 0.95; scene.add(person.g);
		for (const o of [camp, pit, person.g]) o.traverse((m) => { m.castShadow = m.receiveShadow = true; });
		// Pasir memakai shader sendiri, jadi bayangan ditangkap bidang transparan di atasnya.
		const shade = new Mesh(new PlaneGeometry(60, 12).rotateX(-Math.PI / 2).translate(0, 0.01, 4), new ShadowMaterial({ color: 0x3a2a18, opacity: 0.38 })); shade.receiveShadow = true; scene.add(shade);
		const c = sun.shadow.camera; c.left = c.bottom = -6; c.right = c.top = 6; c.far = 40;
		sun.castShadow = true; sun.shadow.mapSize.set(2048, 2048); sun.shadow.normalBias = 0.02;
	}
	return {
		scene, camera, sky: dark ? NIGHT_SKY : DAY_SKY, eye: new Vector3(0, 2.1, 9), look: new Vector3(0, 2.75, -10),
		resize(aspect: number, w: number, hgt: number) {
			// Tenda dan api di tepi kiri supaya tidak tertutup jendela di tengah.
			camp.position.set(-3.15 * aspect * 0.8, 0, 1.5); pit.position.set(-2.45 * aspect * 0.66, 0, 3.1); fire.copy(pit.position).setY(0.5);
			person?.g.position.set(camp.position.x + Math.min(2.2, 1.5 + aspect * 0.5), 0, 1.3); // merapat di layar sempit supaya laptop tidak terpotong
			sun.target.position.copy(camp.position); sun.position.copy(camp.position).add(sunDir);
			uRes.value.set(w, hgt); uScale.value = hgt * 1.2;
		},
		tick(t: number) {
			uTime.value = t; person?.tick(t);
			if (!light) return;
			uFlick.value = 0.85 + 0.16 * Math.sin(t * 9.1) * Math.sin(t * 5.3 + 1) + 0.1 * n2(t * 7, 3); light.intensity = 20 * uFlick.value;
		}
	};
}

export function createScene(canvas: HTMLCanvasElement, opts: { dark: () => boolean; paused: () => boolean }) {
	const gl = new WebGLRenderer({ canvas, antialias: true, powerPreference: 'low-power' });
	gl.autoClear = false;
	gl.shadowMap.enabled = true;
	gl.setPixelRatio(Math.min(devicePixelRatio, 1.5));
	const still = matchMedia('(prefers-reduced-motion: reduce)').matches, worlds: Record<string, ReturnType<typeof make>> = {}, mouse = new Vector2(), drift = new Vector2(), v = new Vector3();
	function make(dark: boolean) {
		const w = beachScene(dark), u = { uTime: { value: 0 }, uAspect: { value: 1 }, uHor: { value: 0.5 } };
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
		s.tick(t);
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
