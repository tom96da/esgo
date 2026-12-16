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

// moduleKey names a module record, which is apart for each realm that loads its file.
type moduleKey struct {
	realm *es.Realm
	path  string
}

// hostLoadImportedModule is HostLoadImportedModule. A specifier is a path relative to the file of the module that
// imports it, or of the test otherwise, and the module is loaded at once.
func (host *testHost) hostLoadImportedModule(c *es.Agent, referrer exec.Referrer, request ir.ModuleRequest,
	payload *exec.Payload,
) {
	base, realm := host.test.File, referrer.Realm
	switch {
	case referrer.Module != nil:
		base, realm = host.paths[referrer.Module], referrer.Module.Realm
	case referrer.Script != nil:
		realm = referrer.Script.Realm
	}
	m, thrown := host.load(c, realm, filepath.Join(filepath.Dir(base), request.Specifier))
	exec.FinishLoadingImportedModule(c, referrer, request, payload, m, thrown)
}

// load returns the module record of the file at path in the realm r, which it parses on its first request.
func (host *testHost) load(c *es.Agent, r *es.Realm, path string) (*exec.Module, *es.Throw) {
	if m := host.modules[moduleKey{r, path}]; m != nil {
		return m, nil
	}
	text, err := host.read(path)
	if err != nil {
		return nil, &es.Throw{Value: es.NewError(c, es.Error, err.Error()).Value()}
	}
	m, early := host.engine.ParseModule(r, filepath.ToSlash(path), text)
	if early != nil {
		return nil, &es.Throw{Value: early.Value()}
	}
	host.add(r, path, m)
	return m, nil
}

// add records the module of the file at path in the realm r.
func (host *testHost) add(r *es.Realm, path string, m *exec.Module) {
	host.modules[moduleKey{r, path}], host.paths[m] = m, path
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
