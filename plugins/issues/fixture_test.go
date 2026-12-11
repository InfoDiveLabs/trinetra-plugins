package main

import "encoding/base64"

// fakeToken decodes a base64 test fixture so secret-shaped strings never appear in the source.
func fakeToken(enc string) string {
	b, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		panic(err)
	}
	return string(b)
}
