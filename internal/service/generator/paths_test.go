package generator

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kilnix/kilnix/internal/llm"
	"github.com/kilnix/kilnix/internal/model"
)

func TestApplyPatchesWritesInsideProject(t *testing.T) {
	root := t.TempDir()
	s := &Service{}
	p := &model.Project{GitPath: root}

	files, ok, err := s.applyPatches(p, llm.PatchResponse{Files: []llm.FilePatch{
		{Path: "backend/main.go", Content: "package main", Action: "create"},
	}})
	if err != nil {
		t.Fatalf("applyPatches 报错: %v", err)
	}
	if !ok || files == "" {
		t.Fatal("期望成功写入文件")
	}
	data, err := os.ReadFile(filepath.Join(root, "backend", "main.go"))
	if err != nil {
		t.Fatalf("文件未写入: %v", err)
	}
	if string(data) != "package main" {
		t.Fatalf("内容 = %q", data)
	}
}

func TestApplyPatchesRejectsPathTraversal(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "repo")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	s := &Service{}
	p := &model.Project{GitPath: root}

	_, _, err := s.applyPatches(p, llm.PatchResponse{Files: []llm.FilePatch{
		{Path: "../escaped.txt", Content: "evil", Action: "create"},
	}})
	if err == nil {
		t.Fatal("期望拒绝路径穿越")
	}
	if _, statErr := os.Stat(filepath.Join(parent, "escaped.txt")); statErr == nil {
		t.Fatal("路径穿越文件被写到了项目外")
	}
}

func TestDeleteActionRejectsTraversal(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "repo")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(parent, "victim.txt")
	if err := os.WriteFile(victim, []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}

	s := &Service{}
	_, _, err := s.applyPatches(&model.Project{GitPath: root}, llm.PatchResponse{Files: []llm.FilePatch{
		{Path: "../victim.txt", Action: "delete"},
	}})
	if err == nil {
		t.Fatal("期望拒绝越界删除")
	}
	if _, statErr := os.Stat(victim); statErr != nil {
		t.Fatal("项目外文件被删除了")
	}
}
