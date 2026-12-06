// Package service executa pesquisa incremental em arquivos locais de texto e gzip.
package service

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"dex/internal/core/archive"
	"dex/internal/core/files"
)

type scanner struct {
	ctx     context.Context
	opts    Options
	matcher matcher
	emit    func(Match) error
	result  Result
}

const maxLineBytes = 8 * 1024 * 1024

var errStop = errors.New("limite de resultados atingido")

// Search percorre arquivos locais sem seguir links simbólicos e emite
// correspondências de forma incremental, respeitando cancelamento e limites.
func Search(ctx context.Context, opts Options, emit func(Match) error) (Result, error) {
	if err := validateSearchOptions(opts); err != nil {
		return Result{}, err
	}

	match, err := newMatcher(opts)
	if err != nil {
		return Result{}, err
	}

	s := scanner{ctx: ctx, opts: opts, matcher: match, emit: emit}

	info, err := inspectSearchPath(opts.Path)
	if err != nil {
		return Result{}, err
	}

	if info.Mode().IsRegular() {
		err = s.file(opts.Path)
	} else if info.IsDir() {
		err = filepath.WalkDir(opts.Path, s.walkEntry)
	} else {
		return Result{}, errors.New("--path deve indicar um arquivo comum ou um diretório")
	}

	if err == errStop {
		return s.result, nil
	}

	return s.result, err
}

func validateSearchOptions(opts Options) error {
	if strings.TrimSpace(opts.Path) == "" {
		return errors.New("informe --path")
	}

	if opts.Query == "" {
		return errors.New("--query não pode ser vazio")
	}

	if opts.MaxResults < 1 || opts.MaxResults > 100000 {
		return errors.New("--max-results deve estar entre 1 e 100000")
	}

	return nil
}

func inspectSearchPath(path string) (fs.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}

	if info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("caminhos com links simbólicos não são permitidos")
	}

	// Lstat protege a entrada final, mas um ancestral pode ser um link.
	// Recusar também esses caminhos evita varrer diretórios fora da raiz
	// informada, sem acessar seu conteúdo.
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}

	if filepath.Clean(resolved) != filepath.Clean(path) {
		return nil, errors.New("caminhos com links simbólicos não são permitidos")
	}

	return info, nil
}

func (s *scanner) walkEntry(path string, entry fs.DirEntry, walkErr error) error {
	if walkErr != nil {
		return walkErr
	}

	if entry.Type()&os.ModeSymlink != 0 || entry.IsDir() || !entry.Type().IsRegular() {
		return nil
	}

	return s.file(path)
}

// file abre um arquivo de texto ou gzip e percorre as linhas até o limite.
func (s *scanner) file(path string) (retErr error) {
	if err := s.ctx.Err(); err != nil {
		return err
	}

	f, err := os.Open(path)
	if err != nil {
		return err
	}

	defer func() { retErr = files.JoinClose(retErr, f) }()

	input, decompressor, err := archive.OpenMaybeGZIP(path, f)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}

	if decompressor != nil {
		defer func() { retErr = files.JoinClose(retErr, decompressor) }()
	}

	lines := bufio.NewScanner(input)
	lines.Buffer(make([]byte, 64*1024), maxLineBytes)

	s.result.Files++

	return s.scanLines(path, lines)
}

func (s *scanner) scanLines(path string, lines *bufio.Scanner) error {
	line := 0
	for lines.Scan() {
		line++
		if line%256 == 0 {
			if err := s.ctx.Err(); err != nil {
				return err
			}
		}

		if !s.matcher.matches(lines.Bytes()) {
			continue
		}

		s.result.Matches++
		if err := s.emit(Match{File: path, Line: line, Text: previewLine(lines.Bytes())}); err != nil {
			return err
		}

		if s.result.Matches >= s.opts.MaxResults {
			s.result.Limited = true
			return errStop
		}
	}

	if err := lines.Err(); err != nil {
		return fmt.Errorf("%s: linha muito longa (máximo de %d bytes) ou falha de leitura: %w", path, maxLineBytes, err)
	}

	return nil
}
