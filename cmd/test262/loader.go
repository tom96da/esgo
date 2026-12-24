// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/exec"
	"github.com/tom96da/esgo/internal/ir"
)

// moduleKey names a module record, which is apart for each realm that loads its file and for each type it is loaded as.
type moduleKey struct {
	realm *es.Realm
	path  string
	kind  moduleKind
}

// moduleKind is what the type attribute of an import asks for. An import without one asks for a source text module.
type moduleKind struct {
	isGiven bool
	name    string
}

const typeAttribute = "type"

// hostLoadImportedModule is HostLoadImportedModule. A specifier is a path relative to the file of the module that
// imports it, or of the test otherwise, and the module is loaded at once.
func (host *testHost) hostLoadImportedModule(a *es.Agent, referrer exec.Referrer, request ir.ModuleRequest,
	payload *exec.Payload,
) {
	base, realm := host.test.File, referrer.Realm
	switch {
	case referrer.Module != nil:
		base, realm = host.paths[referrer.Module], referrer.Module.Realm
	case referrer.Script != nil:
		realm = referrer.Script.Realm
	}
	key := moduleKey{realm: realm, path: filepath.Join(filepath.Dir(base), request.Specifier)}
	for _, attribute := range request.Attributes { // At most the type, as the host supports no other.
		key.kind = moduleKind{isGiven: true, name: attribute[1]}
	}
	m, thrown := host.load(a, key)
	exec.FinishLoadingImportedModule(a, referrer, request, payload, m, thrown)
}

// load returns the module record of key, whose file it parses on the first request.
func (host *testHost) load(a *es.Agent, key moduleKey) (*exec.Module, *es.Throw) {
	if m := host.modules[key]; m != nil {
		return m, nil
	}
	if key.kind.isGiven && key.kind.name != "json" {
		err := es.NewError(a, es.TypeError, "modules of the type "+es.QuoteName(key.kind.name)+" are not supported")
		return nil, &es.Throw{Value: err.Value()}
	}
	text, err := host.read(key.path)
	if err != nil {
		return nil, &es.Throw{Value: es.NewError(a, es.Error, err.Error()).Value()}
	}
	m, thrown := host.parse(key, text)
	if thrown != nil {
		return nil, thrown
	}
	host.add(key, m)
	return m, nil
}

// parse makes the module record of key from the text of its file.
func (host *testHost) parse(key moduleKey, text string) (*exec.Module, *es.Throw) {
	if key.kind.isGiven {
		return host.engine.ParseJSONModule(key.realm, text)
	}
	m, err := host.engine.ParseModule(text, key.realm, filepath.ToSlash(key.path))
	if err != nil {
		return nil, &es.Throw{Value: host.engine.EarlyError(err).Value()}
	}
	return m, nil
}

// add records the module of key.
func (host *testHost) add(key moduleKey, m *exec.Module) {
	host.modules[key], host.paths[m] = m, key.path
}

// read reads a file of Test262's test directory, through a root that keeps the path from leaving it.
func (host *testHost) read(path string) (string, error) {
	dir := strings.TrimSuffix(host.test.File, filepath.FromSlash(host.test.Path))
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return "", fmt.Errorf("the module %s: %w", path, err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", fmt.Errorf("the test directory: %w", err)
	}
	defer root.Close()
	b, err := root.ReadFile(rel)
	if err != nil {
		return "", fmt.Errorf("the module %s: %w", rel, err)
	}
	return string(b), nil
}
