// MyGo 1.0 beta.16 uses circular corners on Android. Build against a private copy
// so the GL shader, software renderer, clips and hit tests agree without
// modifying the module cache or overriding MyGo's own build overlay.
import { binaryPath } from "mygo-cli";
import { execFileSync, spawnSync } from "node:child_process";
import { chmodSync, cpSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

const moduleName = "github.com/egoist/mygo";

function superellipse(dir) {
  function replace(file, from, to, count = 1) {
    const path = join(dir, "internal", file);
    const src = readFileSync(path, "utf8");
    if (src.split(from).length !== count + 1) {
      throw new Error("Review MyGo's Android corner geometry in " + file);
    }
    chmodSync(path, 0o644);
    writeFileSync(path, src.replaceAll(from, to));
  }

  // x^4 + y^4 = r^4. The distance field uses the fourth root of the
  // sum, and the scanline inset and blurred shadow solve for x at y.
  // A fourth-power curve hugs the corner more closely. Extend its reach
  // before fitting adjacent radii, keeping the theme's visual rounding.
  replace("scene/scene.go", "return cornersGeneral(r, radii, continuous)",
    "for i := range radii { radii[i] *= 1.6 }\n\treturn cornersGeneral(r, radii, continuous)");
  replace("gpu/gl/shader.glsl", "return length(max(a, vec2(0.0)))",
    "vec2 squared = max(a, vec2(0.0));\n\tsquared *= squared;\n\treturn sqrt(sqrt(dot(squared, squared)))");
  replace("gpu/gl/shader.glsl", "sqrt(max(0.0, corner * corner - delta * delta))",
    "sqrt(sqrt(max(0.0, corner*corner*corner*corner - delta*delta*delta*delta)))");
  replace("scene/effect.go", "math.Sqrt(float64(mx*mx+my*my))",
    "math.Sqrt(math.Sqrt(float64(mx*mx*mx*mx+my*my*my*my)))");
  replace("raster/raster.go", "math.Sqrt(float64(ax*ax+ay*ay))",
    "math.Sqrt(math.Sqrt(float64(ax*ax*ax*ax+ay*ay*ay*ay)))");
  replace("raster/raster.go", "math.Sqrt(float64(rad*rad-dy*dy))",
    "math.Sqrt(math.Sqrt(float64(max(0, rad*rad*rad*rad-dy*dy*dy*dy))))");
  for (const [file, count] of [["raster/raster.go", 2], ["raster/transform.go", 1]]) {
    replace(file, "math.Sqrt(float64(max(0, corner*corner-delta*delta)))",
      "math.Sqrt(math.Sqrt(float64(max(0, corner*corner*corner*corner-delta*delta*delta*delta))))", count);
  }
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
  superellipse(dir);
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
