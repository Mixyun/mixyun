package plugins

import (
	"fmt"
	"net/http"
	"net/http/httptest"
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
