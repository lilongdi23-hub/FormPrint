// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

func cadFolder() string {
	d, e := os.UserConfigDir()
	must(e)
	return join(d, "FormPrint", "CAD-0.0.23")
}
func cadReady() bool {
	return exists(join(cadFolder(), "occt-import-js.js")) && exists(join(cadFolder(), "occt-import-js.wasm"))
}
func installCAD() bool {
	client := http.Client{Timeout: 90 * time.Second}
	res, e := client.Get("https://registry.npmjs.org/occt-import-js/-/occt-import-js-0.0.23.tgz")
	must(e)
	defer res.Body.Close()
	assert(res.StatusCode == 200, "CAD 组件下载失败，请检查网络")
	b, e := io.ReadAll(io.LimitReader(res.Body, 6<<20))
	must(e)
	return extractCAD(b)
}
func extractCAD(b []byte) bool {
	assert(fmt.Sprintf("%x", sha256.Sum256(b)) == "eaab9ca7bf02799360d8fc70468dc8bf78eb2073c3fafb1ff982006e558fc1f3", "CAD 文件校验不通过，未安装")
	gz, e := gzip.NewReader(bytes.NewReader(b))
	must(e)
	defer gz.Close()
	tr := tar.NewReader(gz)
	d := cadFolder()
	must(os.MkdirAll(d, 0700))
	for {
		h, e := tr.Next()
		if e == io.EOF {
			break
		}
		must(e)
		for _, n := range []string{"occt-import-js.js", "occt-import-js.wasm", "license.occt.txt", "license.occt-import-js.txt"} {
			if h.Name == "package/dist/"+n {
				a, e := io.ReadAll(tr)
				must(e)
				write(join(d, n), a)
			}
		}
	}
	assert(cadReady(), "CAD 组件不完整")
	return true
}
