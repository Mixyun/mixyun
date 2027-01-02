// MyGo 1.0 beta.16 uses circular corners on Android. Build against a private copy
// so the GL shader, software renderer, clips and hit tests agree without
// modifying the module cache or overriding MyGo's own build overlay.
import { binaryPath } from "mygo-cli";
import { execFileSync, spawnSync } from "node:child_process";
import { chmodSync, cpSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

const moduleName = "github.com/egoist/mygo";

function patchAndroid(dir) {
  const read = file => readFileSync(join(dir, file), "utf8");
  function update(file, edit) {
    const path = join(dir, file);
    const result = edit(read(file));
    chmodSync(path, 0o644);
    writeFileSync(path, result);
  }
  function section(src, start, end) {
    const first = src.indexOf(start);
    const last = src.indexOf(end, first + start.length);
    if (first < 0 || last < 0) throw new Error("Review MyGo section " + start);
    return src.slice(first, last);
  }
  function replace(src, from, to, count = 1) {
    if (src.split(from).length !== count + 1) throw new Error("Review MyGo code at " + from);
    return src.replaceAll(from, to);
  }

  // MyGo pins the Go event loop to its own OS thread before recording its
  // identity. Android can check that thread directly on every signal read
  // instead of formatting a stack trace. The JVM's UI thread is separate.
  const locked = "runtime.LockOSThread()\n\tmainGoroutine.Store(goroutineID())";
  update("internal/mobile/start.go", src => replace(src, locked,
    locked + "\n\tmainThreadID.Store(threadID())\n\tdefer mainThreadID.Store(0)"));
  update("internal/mobile/backend.go", src => {
    src = replace(src, '"sync/atomic"', '"sync/atomic"\n\t"syscall"');
    src = replace(src, "var mainGoroutine atomic.Uint64", `var mainGoroutine atomic.Uint64
var mainThreadID atomic.Int64

func threadID() int64 { return int64(syscall.Gettid()) }`);
    return replace(src, "id := b.mainID.Load()", `if tid := mainThreadID.Load(); tid != 0 {
		return threadID() == tid
	}
	id := b.mainID.Load()`);
  });

  // Enable MyGo's built-in continuous geometry throughout this private build.
  update("ui/paint.go", src => replace(replace(src, '\t"runtime"\n', ''),
    'const continuousCorners = runtime.GOOS == "darwin"', 'const continuousCorners = true'));
  const gl = "internal/gpu/gl/";
  update(gl + "gl.go", src => replace(src, "s = b.Build(s, r.imageTexture)",
    "b.SplitCorners()\n\ts = b.Build(s, r.imageTexture)"));

  // The Vulkan backend already implements the rasterizer's curves in GLSL.
  // GLES shares one program for both radius signs, so enable the Vulkan
  // specialization and keep its per-instance test for negative radii.
  const vk = read("internal/gpu/vulkan/shader.glsl");
  const geometry = section(vk, "// Continuous corners are", "// Frame is where");
  // The outer quarter circle bounds the continuous corner's inset. Nine
  // sigma inside both sides, erf2 rounds to ±1 even at that inset. Skip
  // the iterative curve solve along the long edges of floating bars.
  const shadows = replace(section(vk, "// The blurred rounded box", "// toLinear and toSRGB"),
    "curved = v < cc.e ? h.x - contInset(cc, v) : h.x;",
    `float insetBound = v < cc.e ? cc.e - sqrt(v * (2.0 * cc.e - v)) : 0.0;
        if (h.x - abs(x) >= insetBound + 9.0 * sigma) return 1.0;
        curved = h.x - contInset(cc, v);`);
  function shadowRadii(src) {
    for (const r of ["vInner", "vRadii"]) {
      src = replace(src, "float corner = max(max(" + r + ".x, " + r + ".y), max(" + r + ".z, " + r + ".w));",
        "vec4 corner = " + r + ";");
    }
    return src;
  }
  update(gl + "shader.glsl", src => {
    src = replace(src, section(src, "// rectCoverage returns", "vec4 premul"),
      "const bool kContinuous = true;\n" + geometry);
    src = replace(src, section(src, "// The blurred rounded box", "\n#endif"), shadows);
    src = replace(src, "float d = sdRoundRect(", "float d = localValue(", 2);
    src = replace(src, "n += sdRoundRect(", "n += localValue(", 2);
    // MyGo captures backdrops in a linearly filtered RGBA8 texture.
    // Sample at the intersection of four texels to average a 2x2 block
    // in one lookup. Keep the original edge and transparent-image rules.
    const origin = "ivec2 o = uOrigin + ivec2(gl_FragCoord.xy) * uDown;";
    src = replace(src, origin, origin + `
    if (uMode == 0 && (uDown & 1) == 0 && all(lessThanEqual(o + ivec2(uDown - 1), uLimit))) {
        vec2 texel = 1.0 / vec2(textureSize(uSrc, 0));
        vec2 base = vec2(o.x - uShift.x, uShift.y - o.y + 1);
        vec4 sum = vec4(0.0);
        for (int y = 1; y < uDown; y += 2) {
            for (int x = 1; x < uDown; x += 2) {
                sum += textureLod(uSrc, (base + vec2(x, -y)) * texel, 0.0);
            }
        }
        passColor = sum * (4.0 / float(uDown * uDown));
        return;
    }`);
    return shadowRadii(src);
  });
  update(gl + "classes.glsl", src => shadowRadii(replace(src, "sdRoundRect(", "localValue(", 2)));
}

function androidWorkspace(root) {
  const { Dir } = JSON.parse(execFileSync("go", ["mod", "download", "-json", moduleName], { encoding: "utf8" }));
  const dir = join(root, "mygo");
  cpSync(Dir, dir, { recursive: true });
  // Go stores cached modules read-only. The temporary directories need
  // write permission for cleanup, even after a failed build.
  chmodSync(dir, 0o755);
  for (const entry of readdirSync(dir, { recursive: true, withFileTypes: true })) {
    if (entry.isDirectory()) chmodSync(join(entry.parentPath, entry.name), 0o755);
  }
  patchAndroid(dir);
  execFileSync("go", ["work", "init", process.cwd()], { cwd: root });
  execFileSync("go", ["work", "edit", "-replace=" + moduleName + "=./mygo"], { cwd: root });
  return join(root, "go.work");
}

const args = process.argv.slice(2);
const android = args.some(arg => /^(?:--?platform=)?android(?:\/|$)/.test(arg));
const root = android && mkdtempSync(join(tmpdir(), "mixyun-android-"));
try {
  const env = { ...process.env };
  if (android) env.GOWORK = androidWorkspace(root);
  const result = spawnSync(binaryPath(), args, { env, stdio: "inherit" });
  if (result.error) throw result.error;
  process.exitCode = result.status ?? 1;
} finally {
  if (root) rmSync(root, { recursive: true, force: true });
}
