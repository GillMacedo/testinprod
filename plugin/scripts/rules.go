package main

import "strings"

// knownRule names a package, or a package and everything below it when
// Pattern ends in "/...", whose only job is testing. Each Why says what the
// package is.
type knownRule struct {
	Pattern string
	Why     string
}

// knownTestOnly lists standard library and third-party packages that exist
// for tests. A program that links one of them carries test code, and runs
// its package initializers, at every start.
var knownTestOnly = []knownRule{
	{"testing", "Go's test framework"},
	{"testing/...", "a standard library package for tests"},
	{"net/http/httptest", "the standard library's HTTP test server and recorder"},
	{"github.com/stretchr/testify/...", "testify, an assertion and mocking library for tests"},
	{"github.com/golang/mock/...", "gomock, a mocking framework for tests"},
	{"go.uber.org/mock/...", "gomock, a mocking framework for tests"},
	{"github.com/onsi/ginkgo/...", "Ginkgo, a test framework"},
	{"github.com/onsi/gomega/...", "Gomega, a matcher library for tests"},
	{"github.com/testcontainers/testcontainers-go/...", "Testcontainers, which starts Docker containers for tests"},
	{"github.com/ory/dockertest/...", "dockertest, which starts Docker containers for tests"},
	{"github.com/DATA-DOG/go-sqlmock", "go-sqlmock, a database/sql mock for tests"},
	{"github.com/pashagolub/pgxmock/...", "pgxmock, a pgx mock for tests"},
	{"github.com/alicebob/miniredis/...", "miniredis, an in-memory Redis server for tests"},
	{"github.com/jarcoal/httpmock", "httpmock, an HTTP mock for tests"},
	{"github.com/h2non/gock", "gock, an HTTP mock for tests"},
	{"go.uber.org/goleak", "goleak, a goroutine leak checker for tests"},
	{"gotest.tools/...", "gotest.tools, an assertion library for tests"},
	{"github.com/frankban/quicktest", "quicktest, an assertion library for tests"},
	{"github.com/matryer/is", "is, an assertion library for tests"},
	{"github.com/maxatome/go-testdeep/...", "go-testdeep, an assertion library for tests"},
	{"github.com/smartystreets/goconvey/...", "GoConvey, a test framework"},
	{"github.com/franela/goblin", "Goblin, a test framework"},
	{"github.com/fortytw2/leaktest", "leaktest, a goroutine leak checker for tests"},
	{"github.com/sebdah/goldie/...", "goldie, a golden file library for tests"},
	{"github.com/gkampitakis/go-snaps/...", "go-snaps, a snapshot library for tests"},
	{"github.com/bradleyjkemp/cupaloy/...", "cupaloy, a snapshot library for tests"},
	{"github.com/rogpeppe/go-internal/testscript", "testscript, a script-based test framework"},
	{"github.com/brianvoe/gofakeit/...", "gofakeit, a fake data generator"},
	{"github.com/go-faker/faker/...", "faker, a fake data generator"},
	{"github.com/bxcodec/faker/...", "faker, a fake data generator"},
	{"go.uber.org/zap/zaptest/...", "zaptest, zap's logger for tests"},
	{"sigs.k8s.io/controller-runtime/pkg/envtest/...", "envtest, which starts etcd and kube-apiserver for tests"},
	{"sigs.k8s.io/controller-runtime/pkg/client/fake", "controller-runtime's fake client for tests"},
	{"k8s.io/client-go/kubernetes/fake", "client-go's fake clientset for tests"},
}

// matchPattern reports whether importPath matches a go-style pattern: an
// exact path, or a path ending in "/..." that matches it and everything
// below it.
func matchPattern(pattern, importPath string) bool {
	if base, ok := strings.CutSuffix(pattern, "/..."); ok {
		return importPath == base || strings.HasPrefix(importPath, base+"/")
	}
	return importPath == pattern
}

func matchAny(patterns []string, importPath string) bool {
	for _, p := range patterns {
		if matchPattern(p, importPath) {
			return true
		}
	}
	return false
}

func knownWhy(importPath string) (string, bool) {
	for _, r := range knownTestOnly {
		if matchPattern(r.Pattern, importPath) {
			return r.Why, true
		}
	}
	return "", false
}

// testNameExceptions are words that end in "test" but don't mean tests.
var testNameExceptions = map[string]bool{
	"latest": true, "contest": true, "attest": true, "protest": true, "detest": true,
	"greatest": true, "fastest": true, "smallest": true, "shortest": true, "hottest": true,
	"smartest": true, "cutest": true,
}

// testNames are path elements that name test helpers by convention.
var testNames = map[string]bool{
	"testing": true, "testutil": true, "testutils": true, "testhelper": true, "testhelpers": true,
	"testdata": true, "testenv": true, "testfixtures": true, "testsupport": true, "testcommon": true,
	"testkit": true, "testserver": true, "testlib": true, "testtools": true, "testing_utils": true,
	"mock": true, "mocks": true, "mocking": true, "fake": true, "fakes": true,
	"test": true, "tests": true, "e2e": true,
}

// looksLikeTestCode reports whether a package path names test helpers by
// convention: a path element such as testutil, mocks or fakes, or a last
// element like httptest or ekmtest. It returns the element that matched.
//
// A last element ending in "test" counts only when hasPackage reports a
// package named by the rest, as httptest goes with http, so speedtest or
// latest don't match.
func looksLikeTestCode(importPath string, hasPackage func(name string) bool) (string, bool) {
	elems := strings.Split(importPath, "/")
	for i, e := range elems {
		if i == 0 && strings.Contains(e, ".") {
			continue // a host name such as test.example.com
		}
		l := strings.ToLower(e)
		if testNames[l] {
			return e, true
		}
		if i == len(elems)-1 {
			if strings.HasSuffix(l, "test") && len(l) > 4 && !testNameExceptions[l] && hasPackage != nil && hasPackage(strings.TrimSuffix(l, "test")) {
				return e, true
			}
			if strings.HasPrefix(l, "mock") || strings.HasPrefix(l, "fake") {
				return e, true
			}
		}
		if strings.HasPrefix(l, "testutil") || strings.HasPrefix(l, "testhelper") {
			return e, true
		}
	}
	return "", false
}

// classification says why a package counts as test code, if it does.
type classification struct {
	Kind string // "known", "name" or "deny"
	Why  string
}

type classifier struct {
	allow []string
	deny  []string
}

// classify says whether a package is test code. Name rules apply only to
// packages of the main module (inModule), because dependencies name
// production packages fake or testing on purpose, as client-go does.
func (c classifier) classify(importPath string, standard, inModule bool, hasPackage func(string) bool) (classification, bool) {
	if matchAny(c.allow, importPath) {
		return classification{}, false
	}
	if matchAny(c.deny, importPath) {
		return classification{"deny", "listed in --deny"}, true
	}
	if why, ok := knownWhy(importPath); ok {
		return classification{"known", why}, true
	}
	if standard || !inModule {
		return classification{}, false
	}
	if e, ok := looksLikeTestCode(importPath, hasPackage); ok {
		return classification{"name", "named like test code (path element " + e + ")"}, true
	}
	return classification{}, false
}
