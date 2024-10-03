// Copyright 2024 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package gcemeta

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/testing/ftt"
	"go.chromium.org/luci/common/testing/registry"
	"go.chromium.org/luci/common/testing/truth/assert"
	"go.chromium.org/luci/common/testing/truth/should"
)

func init() {
	registry.RegisterCmpOption(cmp.AllowUnexported(response{}))
}

func TestTree(t *testing.T) {
	t.Parallel()

	root := &node{kind: kindDict}
	root.mount("/test/ok").dict(map[string]generator{
		"a": emit("a"),
		"gen": fast(func(_ context.Context, v url.Values) (any, error) {
			return v.Get("var"), nil
		}),
		"expensive": expensive(func(_ context.Context, v url.Values) (any, error) {
			return "zzz", nil
		}),
	})

	root.mount("/test/fail").dict(map[string]generator{
		"not-found": fast(func(context.Context, url.Values) (any, error) {
			return nil, errors.Reason("boom").Tag(statusTag(http.StatusNotFound)).Err()
		}),
		"transient": fast(func(context.Context, url.Values) (any, error) {
			return nil, errors.Reason("boom").Err()
		}),
	})

	call := func(url, expectedCT string) (code int, body string, hdr http.Header) {
		req := httptest.NewRequest("GET", url, nil)
		req.Header.Add("Metadata-Flavor", "Google")
		resp := httptest.NewRecorder()
		serveMetadata(root, resp, req)
		hdr = resp.Result().Header
		assert.That(t, hdr.Get("Content-Type"), should.Equal(expectedCT))
		assert.That(t, hdr.Get("Metadata-Flavor"), should.Equal("Google"))
		assert.That(t, hdr.Get("Server"), should.Equal("Metadata Server for LUCI"))
		assert.That(t, hdr.Get("X-Frame-Options"), should.Equal("SAMEORIGIN"))
		assert.That(t, hdr.Get("X-Xss-Protection"), should.Equal("0"))
		return resp.Code, resp.Body.String(), hdr
	}

	expectErr := func(url string) (code int, body string) {
		code, body, _ = call(url, "text/plain; charset=utf-8")
		return code, strings.TrimSpace(body)
	}

	// Root listing.
	code, body, _ := call("http://example.com", contentTypeText)
	assert.That(t, code, should.Equal(200))
	assert.That(t, body, should.Equal("test/\n"))
	code, body, _ = call("http://example.com/", contentTypeText)
	assert.That(t, code, should.Equal(200))
	assert.That(t, body, should.Equal("test/\n"))

	// Non-root listing.
	code, body, _ = call("http://example.com/test/", contentTypeText)
	assert.That(t, code, should.Equal(200))
	assert.That(t, body, should.Equal("fail/\nok/\n"))

	// Recursive JSON listing.
	code, body, hdr := call("http://example.com/test/ok/?recursive=true&var=zzz", contentTypeJSON)
	assert.That(t, code, should.Equal(200))
	assert.That(t, body, should.Equal(`{"a":"a","gen":"zzz"}`))
	assert.That(t, hdr.Get("Etag"), should.Equal("058199eb2bb203ed"))

	// Recursive text listing.
	code, body, hdr = call("http://example.com/test/ok/?recursive=true&var=zzz&alt=text", contentTypeText)
	assert.That(t, code, should.Equal(200))
	assert.That(t, body, should.Equal("a a\ngen zzz\n"))
	assert.That(t, hdr.Get("Etag"), should.Equal("1d83d66ead2093f8"))

	// Getting content.
	code, body, hdr = call("http://example.com/test/ok/a", contentTypeText)
	assert.That(t, code, should.Equal(200))
	assert.That(t, body, should.Equal("a"))
	assert.That(t, hdr.Get("Etag"), should.Equal("ca978112ca1bbdca"))

	// Getting "slow" content.
	code, body, hdr = call("http://example.com/test/ok/expensive", contentTypeText)
	assert.That(t, code, should.Equal(200))
	assert.That(t, body, should.Equal("zzz"))
	assert.That(t, hdr.Get("Etag"), should.Equal("")) // no Etag

	// Getting content as JSON.
	code, body, hdr = call("http://example.com/test/ok/a?alt=json", contentTypeJSON)
	assert.That(t, code, should.Equal(200))
	assert.That(t, body, should.Equal(`"a"`))
	assert.That(t, hdr.Get("Etag"), should.Equal("ac8d8342bbb2362d"))

	// Redirect to the node listing.
	code, body, hdr = call("http://example.com/test/ok", "text/html")
	assert.That(t, code, should.Equal(301))
	assert.That(t, body, should.Equal("/test/ok/\n"))
	assert.That(t, hdr.Get("Location"), should.Equal("http://example.com/test/ok/"))

	// Unknown item.
	code, body = expectErr("http://example.com/test/unknown")
	assert.That(t, code, should.Equal(404))
	assert.That(t, body, should.Equal(`Metadata directory "/test" doesn't have "unknown"`))

	// Traversing a leaf.
	code, body = expectErr("http://example.com/test/ok/a/deeper")
	assert.That(t, code, should.Equal(404))
	assert.That(t, body, should.Equal(`Metadata "/test/ok/a" can't be listed`))

	// Listing a leaf
	code, body = expectErr("http://example.com/test/ok/a/")
	assert.That(t, code, should.Equal(404))
	assert.That(t, body, should.Equal(`Metadata "/test/ok/a" can't be listed`))

	// Failing item.
	code, body = expectErr("http://example.com/test/fail/not-found")
	assert.That(t, code, should.Equal(404))
	assert.That(t, body, should.Equal("boom"))

	// Transient error.
	code, body = expectErr("http://example.com/test/fail/transient")
	assert.That(t, code, should.Equal(503))
	assert.That(t, body, should.Equal("boom"))

	// alt=json for plain listing.
	code, body = expectErr("http://example.com/test/?alt=json")
	assert.That(t, code, should.Equal(400))
	assert.That(t, body, should.Equal(`Non-recursive directory listings do not support ?alt.`))

	// Wrong method.
	req := httptest.NewRequest("POST", "http://example.com", nil)
	resp := httptest.NewRecorder()
	serveMetadata(root, resp, req)
	assert.That(t, resp.Code, should.Equal(405))
	assert.That(t, resp.Body.String(), should.Equal("Method not allowed\n"))

	// Missing required header.
	req = httptest.NewRequest("GET", "http://example.com", nil)
	resp = httptest.NewRecorder()
	serveMetadata(root, resp, req)
	assert.That(t, resp.Code, should.Equal(400))
	assert.That(t, resp.Body.String(), should.Equal("Bad Metadata-Flavor: got \"\", want \"Google\"\n"))

	// Forbidden header.
	req = httptest.NewRequest("GET", "http://example.com", nil)
	req.Header.Add("Metadata-Flavor", "Google")
	req.Header.Add("X-Forwarded-For", "zzz")
	resp = httptest.NewRecorder()
	serveMetadata(root, resp, req)
	assert.That(t, resp.Code, should.Equal(400))
	assert.That(t, resp.Body.String(), should.Equal("Forbidden X-Forwarded-For header \"zzz\"\n"))
}

func TestRecursiveListing(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	root := &node{kind: kindDict}
	root.mount("/a").dict(map[string]generator{
		"int-leaf":        emit(123),
		"str-leaf":        emit("str"),
		"list-leaf":       emit([]string{"a", "b"}),
		"list-leaf-empty": emit([]string{}),
		"dict-leaf":       emit(map[string]string{"not-jsoninifed": "x", "b": "y"}),
		"dict-leaf-empty": emit(map[string]string{}),
		"expensive":       expensive(nil), // will not be called, can be nil
		"skipped": fast(func(context.Context, url.Values) (any, error) {
			return nil, errors.Reason("boom").Tag(statusTag(http.StatusNotFound)).Err()
		}),
	})

	root.mount("/a/list-node").list([]generator{emit("a"), emit("b")})
	root.mount("/a/list-node-empty").list([]generator{})

	root.mount("/a/dict-node").dict(map[string]generator{"a": emit("a")})
	root.mount("/a/dict-node-empty").dict(map[string]generator{})

	ftt.Run("JSON", t, func(t *ftt.Test) {
		resp, err := recursiveJSONListing(ctx, root, nil)
		assert.That(t, err, should.ErrLike(nil))
		assert.Loosely(t, resp, should.Match(&response{
			contentType: contentTypeJSON,
			body: []byte(
				`{"a":{"dictLeaf":{"b":"y","not-jsoninifed":"x"},` +
					`"dictLeafEmpty":{},` +
					`"dictNode":{"a":"a"},` +
					`"dictNodeEmpty":{},` +
					`"intLeaf":123,` +
					`"listLeaf":["a","b"],` +
					`"listLeafEmpty":[],` +
					`"listNode":["a","b"],` +
					`"listNodeEmpty":[],` +
					`"strLeaf":"str"}}`),
		}))
	})

	ftt.Run("Text", t, func(t *ftt.Test) {
		resp, err := recursiveTextListing(ctx, root, nil)
		assert.That(t, err, should.ErrLike(nil))
		assert.Loosely(t, resp, should.Match(&response{
			contentType: contentTypeText,
			body: []byte(
				"a/dict-leaf b y\n" +
					"a/dict-leaf not-jsoninifed x\n" +
					"a/dict-node/a a\n" +
					"a/int-leaf 123\n" +
					"a/list-leaf a\n" +
					"a/list-leaf b\n" +
					"a/list-node/0 a\n" +
					"a/list-node/1 b\n" +
					"a/str-leaf str\n"),
		}))
	})
}

func TestPlainListing(t *testing.T) {
	t.Parallel()

	n := &node{kind: kindDict}
	n.mount("/a/leaf").leaf(emit(123))
	n.mount("/a/more").dict(map[string]generator{"deeper": emit(123)})
	n.mount("/a/expensive").leaf(expensive(nil)) // will not be called, can be nil

	resp, err := plainListing(n.children["a"])
	assert.That(t, err, should.ErrLike(nil))
	assert.Loosely(t, resp, should.Match(&response{
		contentType: contentTypeText,
		body:        []byte("expensive\nleaf\nmore/\n"),
	}))

	resp, err = plainListing(n.children["a"].children["more"])
	assert.That(t, err, should.ErrLike(nil))
	assert.Loosely(t, resp, should.Match(&response{
		contentType: contentTypeText,
		body:        []byte("deeper\n"), // one-item listings have trailing "\n"
	}))
}

func TestNodeContent(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	ftt.Run("Non-leaf", t, func(t *ftt.Test) {
		resp, err := nodeContent(ctx, &node{kind: kindDict, path: "/some"}, nil, "")
		assert.That(t, err, should.ErrLike(nil))
		assert.Loosely(t, resp, should.Match(&response{
			redirect: "/some/",
		}))
	})

	ftt.Run("Map", t, func(t *ftt.Test) {
		n := &node{
			kind:    kindLeaf,
			content: emit(map[string]string{"a": "b", "c": "d"}),
		}

		// JSON by default.
		resp, err := nodeContent(ctx, n, nil, "")
		assert.That(t, err, should.ErrLike(nil))
		assert.Loosely(t, resp, should.Match(&response{
			contentType: contentTypeJSON,
			body:        []byte(`{"a":"b","c":"d"}`),
		}))

		// alt=text makes it text.
		resp, err = nodeContent(ctx, n, nil, "text")
		assert.That(t, err, should.ErrLike(nil))
		assert.Loosely(t, resp, should.Match(&response{
			contentType: contentTypeText,
			body:        []byte("a b\nc d\n"),
		}))
	})

	ftt.Run("List", t, func(t *ftt.Test) {
		n := &node{
			kind:    kindLeaf,
			content: emit([]string{"a", "b"}),
		}

		// Text by default.
		resp, err := nodeContent(ctx, n, nil, "")
		assert.That(t, err, should.ErrLike(nil))
		assert.Loosely(t, resp, should.Match(&response{
			contentType: contentTypeText,
			body:        []byte("a\nb\n"),
		}))

		// alt=json makes it JSON.
		resp, err = nodeContent(ctx, n, nil, "json")
		assert.That(t, err, should.ErrLike(nil))
		assert.Loosely(t, resp, should.Match(&response{
			contentType: contentTypeJSON,
			body:        []byte(`["a","b"]`),
		}))
	})

	ftt.Run("String", t, func(t *ftt.Test) {
		n := &node{
			kind:    kindLeaf,
			content: emit("abc"),
		}

		// Text by default. No trailing new line.
		resp, err := nodeContent(ctx, n, nil, "")
		assert.That(t, err, should.ErrLike(nil))
		assert.Loosely(t, resp, should.Match(&response{
			contentType: contentTypeText,
			body:        []byte("abc"),
		}))

		// alt=json makes it JSON.
		resp, err = nodeContent(ctx, n, nil, "json")
		assert.That(t, err, should.ErrLike(nil))
		assert.Loosely(t, resp, should.Match(&response{
			contentType: contentTypeJSON,
			body:        []byte(`"abc"`),
		}))
	})

	ftt.Run("Int", t, func(t *ftt.Test) {
		n := &node{
			kind:    kindLeaf,
			content: emit(123),
		}

		// Text and JSON look the same. Only content type is different.
		resp, err := nodeContent(ctx, n, nil, "")
		assert.That(t, err, should.ErrLike(nil))
		assert.Loosely(t, resp, should.Match(&response{
			contentType: contentTypeText,
			body:        []byte("123"),
		}))

		// alt=json makes it JSON content type.
		resp, err = nodeContent(ctx, n, nil, "json")
		assert.That(t, err, should.ErrLike(nil))
		assert.Loosely(t, resp, should.Match(&response{
			contentType: contentTypeJSON,
			body:        []byte("123"),
		}))
	})

	ftt.Run("Propagates err", t, func(t *ftt.Test) {
		testErr := errors.New("boom")

		n := &node{
			kind: kindLeaf,
			content: fast(func(context.Context, url.Values) (any, error) {
				return nil, testErr
			}),
		}

		_, err := nodeContent(ctx, n, nil, "")
		assert.That(t, err, should.Equal(testErr))
	})
}

func TestConvertToText(t *testing.T) {
	t.Parallel()

	ok := func(obj any, out []string) {
		res, err := convertToText(obj)
		assert.That(t, err, should.ErrLike(nil))
		assert.That(t, res, should.Match(out))
	}

	ok(nil, []string{"null"})
	ok(123, []string{"123"})
	ok(123.4, []string{"123.4"})
	ok("blah", []string{"blah"})
	ok([]int{1, 2}, []string{"1", "2"})
	ok([]string{"a", "b"}, []string{"a", "b"})
	ok(map[string]int{"a": 1, "b": 2}, []string{"a 1", "b 2"})
	ok(map[string]any{"a": []int{1}, "b": map[string]int{"z": 2}}, []string{"a [1]", `b {"z":2}`})
}

func TestJSONKey(t *testing.T) {
	t.Parallel()

	assert.That(t, jsonKey(""), should.Equal(""))
	assert.That(t, jsonKey("some"), should.Equal("some"))
	assert.That(t, jsonKey("some-more"), should.Equal("someMore"))
	assert.That(t, jsonKey("some-even-more"), should.Equal("someEvenMore"))
}
