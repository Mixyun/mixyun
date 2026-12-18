package plugins

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCryptoPrimitives(t *testing.T) {
	h := newTestHost(t)
	h.install("crypto", manifest("crypto"), map[string]string{"index.js": `
export default function activate(api) {
  const key = "0123456789abcdef";
  const iv = "fedcba9876543210";
  const enc = api.crypto.aesEncrypt("secret message", key, iv, { mode: "cbc" });
  const dec = api.crypto.aesDecrypt(enc, key, iv, { mode: "cbc" });
  const text = String.fromCharCode(...dec);
  const ecb = api.crypto.aesEncrypt("ecb text", key, null, { mode: "ecb" });
  const ecbDec = String.fromCharCode(...api.crypto.aesDecrypt(ecb, key, null, { mode: "ecb" }));
  const raw = api.crypto.aesEncrypt("0123456789abcdef", key, iv, { mode: "cbc", padding: false });
  const rand = api.crypto.randomBytes(16);
  const rsa = api.crypto.rsaEncryptNoPadding(new Uint8Array([2]), "ff", "03");
  api.ui.toast([
    api.crypto.md5("hello"),
    api.crypto.sha256("hello"),
    text,
    ecbDec,
    raw.length,
    rand.length,
    rand.every((b) => typeof b === "number"),
    api.crypto.modPow("02", "0a", "11"),
    rsa.length + ":" + rsa[0],
  ].join("|"));
  try { api.crypto.aesDecrypt("bad", key, iv) } catch (e) { api.ui.toast("refused-aes"); }
  try { api.crypto.aesEncrypt("abc", "short", iv) } catch (e) { api.ui.toast("refused-key"); }
}
`})
	h.enable("crypto")
	const md5 = "5d41402abc4b2a76b9719d911017c592"
	const sha = "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"
	want := fmt.Sprintf("%s|%s|secret message|ecb text|16|16|true|4|1:8", md5, sha)
	h.wait("the crypto results", func() bool { return h.ui.said(want) })
	h.wait("the aes refusal", func() bool { return h.ui.said("refused-aes") })
	h.wait("the key refusal", func() bool { return h.ui.said("refused-key") })
}

func TestFetchSetCookieAndCookieRequest(t *testing.T) {
	h := newTestHost(t)
	srv := testServer(t, func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "a", Value: "1", Path: "/"})
		http.SetCookie(w, &http.Cookie{Name: "b", Value: "2", Path: "/"})
		fmt.Fprint(w, r.Header.Get("Cookie"))
	})
	h.install("cookies", manifest("cookies", "network"), map[string]string{"index.js": fmt.Sprintf(`
export default async function activate(api) {
  const res = await fetch(%q, { headers: { Cookie: "sid=abc" } });
  const cookies = res.headers.getSetCookie();
  api.ui.toast(cookies.length + "|" + cookies.join(";") + "|" + (await res.text()));
}`, srv)})
	h.enable("cookies")
	h.wait("the cookies", func() bool { return h.ui.said("2|a=1; Path=/;b=2; Path=/|sid=abc") })
}

func testServer(t *testing.T, handler func(http.ResponseWriter, *http.Request)) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(handler))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestCryptoArraysSliceViews(t *testing.T) {
	h := newTestHost(t)
	h.install("crypto-views", manifest("crypto-views"), map[string]string{"index.js": `
export default function activate(api) {
  const buf = new ArrayBuffer(8);
  const full = new Uint8Array(buf);
  full.set([0, 1, 2, 3, 4, 5, 6, 7]);
  const expected = api.crypto.md5(new Uint8Array([2, 3, 4, 5]));
  const key = "0123456789abcdef";
  const iv = "fedcba9876543210";
  const cipher = api.crypto.aesEncrypt(new Uint8Array([2, 3, 4, 5]), key, iv);
  const checks = [
    api.crypto.md5(new DataView(buf, 2, 4)),
    api.crypto.md5(new Int8Array(buf, 2, 4)),
    api.crypto.md5(new Uint16Array(buf, 2, 2)),
    api.crypto.md5(new Uint8Array(buf, 2, 4)),
    api.crypto.md5(new Uint32Array(buf, 4, 1)),
  ];
  const last = api.crypto.md5(new Uint8Array([4, 5, 6, 7]));
  const aes = String.fromCharCode(...api.crypto.aesDecrypt(
    api.crypto.aesEncrypt(new DataView(buf, 2, 4), key, iv), key, iv));
  api.ui.toast([
    checks[0] === expected,
    checks[1] === expected,
    checks[2] === expected,
    checks[3] === expected,
    checks[4] === last,
    api.crypto.aesDecrypt(cipher, key, iv).join(",") === "2,3,4,5",
    aes === String.fromCharCode(2, 3, 4, 5),
  ].join("|"));
}
`})
	h.enable("crypto-views")
	h.wait("the view checks", func() bool { return h.ui.said("true|true|true|true|true|true|true") })
}

func TestCryptoRejectsNegativeAndHugeNumbers(t *testing.T) {
	h := newTestHost(t)
	h.install("crypto-limits", manifest("crypto-limits"), map[string]string{"index.js": `
export default function activate(api) {
  const refused = [];
  const attempt = (fn) => {
    try { fn(); refused.push("allowed"); }
    catch (e) { refused.push(e.name); }
  };
  attempt(() => api.crypto.modPow("-02", "0a", "11"));
  attempt(() => api.crypto.modPow("02", "-0a", "11"));
  attempt(() => api.crypto.modPow("02", "0", "11"));
  attempt(() => api.crypto.rsaEncryptNoPadding(new Uint8Array([2]), "-ff", "03"));
  attempt(() => api.crypto.rsaEncryptNoPadding(new Uint8Array([2]), "ff", "-03"));
  attempt(() => api.crypto.rsaEncryptNoPadding(new Uint8Array([2]), "ff", "0"));
  const huge = "f".repeat(1025);
  attempt(() => api.crypto.modPow(huge, "03", "11"));
  attempt(() => api.crypto.modPow("02", huge, "11"));
  attempt(() => api.crypto.modPow("02", "03", huge));
  attempt(() => api.crypto.rsaEncryptNoPadding(new Uint8Array([2]), huge, "03"));
  attempt(() => api.crypto.rsaEncryptNoPadding(new Uint8Array([2]), "ff", huge));
  api.ui.toast(refused.join(","));
}
`})
	h.enable("crypto-limits")
	want := strings.Repeat("TypeError,", 10) + "TypeError"
	h.wait("the refusals", func() bool { return h.ui.said(want) })
}

func TestAtobBtoa(t *testing.T) {
	h := newTestHost(t)
	h.install("base64", manifest("base64"), map[string]string{"index.js": `
export default function activate(api) {
  const latin1 = String.fromCharCode(255, 0);
  const results = [
    btoa("hello"),
    atob(" aGVs bG8= "),
    atob("aGVsbG8"),
    atob(btoa(latin1)) === latin1,
  ];
  try { atob(); results.push("missing-arg-allowed"); } catch (e) { results.push(e.name); }
  try { atob("!!!"); results.push("bad-allowed"); } catch (e) { results.push(e.name); }
  try { btoa("\u4e2d"); results.push("wide-allowed"); } catch (e) { results.push(e.name); }
  try { btoa(); results.push("missing-arg-allowed"); } catch (e) { results.push(e.name); }
  api.ui.toast(results.join("|"));
}
`})
	h.enable("base64")
	h.wait("the base64 results", func() bool {
		return h.ui.said("aGVsbG8=|hello|hello|true|TypeError|TypeError|TypeError|TypeError")
	})
}
