package plugins

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"github.com/grafana/sobek"
)

// The cryptography API plugins use for their own request signing: generic
// primitives, not any service's protocol. Inputs may be strings (UTF-8) or
// bytes (ArrayBuffer or typed array); binary results are ArrayBuffers.

// jsBytes reads a JS string or byte buffer as bytes.
func (pl *plugin) jsBytes(v sobek.Value) ([]byte, error) {
	if v == nil || sobek.IsUndefined(v) || sobek.IsNull(v) {
		return nil, errors.New("expected a string or binary data")
	}
	switch x := v.Export().(type) {
	case string:
		return []byte(x), nil
	case []byte:
		return bytes.Clone(x), nil
	case sobek.ArrayBuffer:
		return bytes.Clone(x.Bytes()), nil
	}
	if obj, ok := v.(*sobek.Object); ok {
		// A view of an ArrayBuffer (a DataView or a typed array other than
		// Uint8Array) covers only [byteOffset, byteOffset+byteLength] of
		// its buffer, not the whole buffer.
		if b := obj.Get("buffer"); b != nil && !sobek.IsUndefined(b) && !sobek.IsNull(b) {
			if ab, ok := b.Export().(sobek.ArrayBuffer); ok {
				offsetValue, lengthValue := obj.Get("byteOffset"), obj.Get("byteLength")
				if offsetValue != nil && !sobek.IsUndefined(offsetValue) &&
					lengthValue != nil && !sobek.IsUndefined(lengthValue) {
					data := ab.Bytes()
					offset, length := offsetValue.ToInteger(), lengthValue.ToInteger()
					if offset < 0 || length < 0 || offset > int64(len(data)) || length > int64(len(data))-offset {
						return nil, errors.New("binary view is out of bounds")
					}
					return bytes.Clone(data[offset : offset+length]), nil
				}
			}
		}
	}
	return nil, errors.New("expected a string or binary data")
}

func (pl *plugin) cryptoMD5(call sobek.FunctionCall) sobek.Value {
	data, err := pl.jsBytes(call.Argument(0))
	if err != nil {
		panic(pl.vm.NewTypeError("crypto.md5: " + err.Error()))
	}
	sum := md5.Sum(data)
	return pl.vm.ToValue(hex.EncodeToString(sum[:]))
}

func (pl *plugin) cryptoSHA256(call sobek.FunctionCall) sobek.Value {
	data, err := pl.jsBytes(call.Argument(0))
	if err != nil {
		panic(pl.vm.NewTypeError("crypto.sha256: " + err.Error()))
	}
	sum := sha256.Sum256(data)
	return pl.vm.ToValue(hex.EncodeToString(sum[:]))
}

func (pl *plugin) cryptoRandomBytes(call sobek.FunctionCall) sobek.Value {
	n := int(call.Argument(0).ToInteger())
	if n < 0 || n > 1<<20 {
		panic(pl.vm.NewTypeError("crypto.randomBytes: length must be from 0 to 1048576"))
	}
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(pl.vm.NewGoError(err))
	}
	return pl.vm.ToValue(pl.vm.NewArrayBuffer(b))
}

func (pl *plugin) cryptoAES(call sobek.FunctionCall, decrypt bool) sobek.Value {
	data, err := pl.jsBytes(call.Argument(0))
	if err != nil {
		panic(pl.vm.NewTypeError("crypto.aes: " + err.Error()))
	}
	key, err := pl.jsBytes(call.Argument(1))
	if err != nil {
		panic(pl.vm.NewTypeError("crypto.aes: key: " + err.Error()))
	}
	if len(key) != 16 && len(key) != 24 && len(key) != 32 {
		panic(pl.vm.NewTypeError("crypto.aes: key must be 16, 24 or 32 bytes"))
	}
	mode := "cbc"
	if v := call.Argument(3); v != nil && !sobek.IsUndefined(v) && !sobek.IsNull(v) {
		mode = strings.ToLower(v.String())
	}
	padding := true
	if v := call.Argument(4); v != nil && !sobek.IsUndefined(v) && !sobek.IsNull(v) {
		padding = v.ToBoolean()
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		panic(pl.vm.NewTypeError("crypto.aes: " + err.Error()))
	}
	var iv []byte
	if mode == "cbc" {
		iv, err = pl.jsBytes(call.Argument(2))
		if err != nil {
			panic(pl.vm.NewTypeError("crypto.aes: iv: " + err.Error()))
		}
		if len(iv) != block.BlockSize() {
			panic(pl.vm.NewTypeError("crypto.aes: iv must be 16 bytes"))
		}
	} else if mode != "ecb" {
		panic(pl.vm.NewTypeError("crypto.aes: mode must be cbc or ecb"))
	}
	var out []byte
	if decrypt {
		if len(data)%aes.BlockSize != 0 {
			panic(pl.vm.NewTypeError("crypto.aes: ciphertext length must be a multiple of 16"))
		}
		out = make([]byte, len(data))
		if mode == "cbc" {
			cipher.NewCBCDecrypter(block, iv).CryptBlocks(out, data)
		} else {
			for i := 0; i < len(data); i += aes.BlockSize {
				block.Decrypt(out[i:i+aes.BlockSize], data[i:i+aes.BlockSize])
			}
		}
		if padding {
			if len(out) == 0 || int(out[len(out)-1]) > aes.BlockSize || int(out[len(out)-1]) == 0 {
				panic(pl.vm.NewTypeError("crypto.aes: bad padding"))
			}
			pad := int(out[len(out)-1])
			if !bytes.Equal(out[len(out)-pad:], bytes.Repeat([]byte{byte(pad)}, pad)) {
				panic(pl.vm.NewTypeError("crypto.aes: bad padding"))
			}
			out = out[:len(out)-pad]
		}
	} else {
		if padding {
			pad := aes.BlockSize - len(data)%aes.BlockSize
			data = append(bytes.Clone(data), bytes.Repeat([]byte{byte(pad)}, pad)...)
		} else if len(data)%aes.BlockSize != 0 {
			panic(pl.vm.NewTypeError("crypto.aes: data length must be a multiple of 16 without padding"))
		}
		out = make([]byte, len(data))
		if mode == "cbc" {
			cipher.NewCBCEncrypter(block, iv).CryptBlocks(out, data)
		} else {
			for i := 0; i < len(data); i += aes.BlockSize {
				block.Encrypt(out[i:i+aes.BlockSize], data[i:i+aes.BlockSize])
			}
		}
	}
	return pl.vm.ToValue(pl.vm.NewArrayBuffer(out))
}

// maxBigHexDigits bounds the bit size of numbers the synchronous big.Int
// operations accept: 1024 hex digits is 4096 bits, which keeps a modular
// exponentiation on the plugin's loop short enough not to stall it.
const maxBigHexDigits = 1024

func parseBigHex(v sobek.Value) (*big.Int, error) {
	s := v.String()
	s = strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(s), "0x"), "0X")
	s = strings.ReplaceAll(s, " ", "")
	if s == "" || strings.HasPrefix(s, "-") || strings.HasPrefix(s, "+") {
		return nil, errors.New("expected a non-negative hexadecimal number")
	}
	if len(s) > maxBigHexDigits {
		return nil, fmt.Errorf("expected at most %d hexadecimal digits", maxBigHexDigits)
	}
	n, ok := new(big.Int).SetString(s, 16)
	if !ok {
		return nil, errors.New("expected a non-negative hexadecimal number")
	}
	return n, nil
}

func (pl *plugin) cryptoModPow(call sobek.FunctionCall) sobek.Value {
	base, err := parseBigHex(call.Argument(0))
	if err != nil {
		panic(pl.vm.NewTypeError("crypto.modPow: base: " + err.Error()))
	}
	exp, err := parseBigHex(call.Argument(1))
	if err != nil {
		panic(pl.vm.NewTypeError("crypto.modPow: exponent: " + err.Error()))
	}
	mod, err := parseBigHex(call.Argument(2))
	if err != nil {
		panic(pl.vm.NewTypeError("crypto.modPow: modulus: " + err.Error()))
	}
	if mod.Sign() <= 0 {
		panic(pl.vm.NewTypeError("crypto.modPow: modulus must be positive"))
	}
	if exp.Sign() <= 0 {
		panic(pl.vm.NewTypeError("crypto.modPow: exponent must be positive"))
	}
	return pl.vm.ToValue(new(big.Int).Exp(base, exp, mod).Text(16))
}

func (pl *plugin) cryptoRSANoPadding(call sobek.FunctionCall) sobek.Value {
	data, err := pl.jsBytes(call.Argument(0))
	if err != nil {
		panic(pl.vm.NewTypeError("crypto.rsaEncryptNoPadding: " + err.Error()))
	}
	mod, err := parseBigHex(call.Argument(1))
	if err != nil {
		panic(pl.vm.NewTypeError("crypto.rsaEncryptNoPadding: modulus: " + err.Error()))
	}
	exp, err := parseBigHex(call.Argument(2))
	if err != nil {
		panic(pl.vm.NewTypeError("crypto.rsaEncryptNoPadding: exponent: " + err.Error()))
	}
	if mod.Sign() <= 0 {
		panic(pl.vm.NewTypeError("crypto.rsaEncryptNoPadding: modulus must be positive"))
	}
	if exp.Sign() <= 0 {
		panic(pl.vm.NewTypeError("crypto.rsaEncryptNoPadding: exponent must be positive"))
	}
	n := new(big.Int).SetBytes(data)
	if n.Cmp(mod) >= 0 {
		panic(pl.vm.NewTypeError("crypto.rsaEncryptNoPadding: data is not smaller than the modulus"))
	}
	outLen := (mod.BitLen() + 7) / 8
	out := make([]byte, outLen)
	new(big.Int).Exp(n, exp, mod).FillBytes(out)
	return pl.vm.ToValue(pl.vm.NewArrayBuffer(out))
}
