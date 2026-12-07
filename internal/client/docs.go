package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// DocSummary is a knowledge-base doc without its content, as the server
// returns it from a move.
//
// Only the fields the provider needs are decoded.
//
//upstream:type DocSummaryResponse
type DocSummary struct {
	// ID is the doc's UUID.
	ID DocID `json:"id"`
	// FolderID is the folder holding the doc, nil at the top level.
	FolderID *DocFolderID `json:"folder_id"`
	// Title is at most 300 characters, trimmed by the server.
	Title string `json:"title"`
	// Revision counts the doc's writes. An update must name it as its base.
	Revision int64 `json:"revision"`
}

// Doc is a knowledge-base doc with its saved content.
//
//upstream:type DocResponse
type Doc struct {
	DocSummary
	// Content is Markdown, at most 2 MB.
	Content string `json:"content"`
}

// DocWrite is a doc as an update left it.
//
//upstream:type DocWriteResponse
type DocWrite struct {
	Doc
	// Merged is true when the server merged the update with changes saved or
	// typed after BaseRevision, instead of refusing it. Only the live editing
	// service merges; without it a stale BaseRevision is a 409.
	Merged bool `json:"merged"`
}

// CreateDocRequest is the body of POST /api/docs. Fields mean the same as on
// Doc; a nil FolderID creates the doc at the top level.
//
//upstream:type CreateDocRequest
type CreateDocRequest struct {
	Title    string       `json:"title"`
	Content  string       `json:"content"`
	FolderID *DocFolderID `json:"folder_id"`
}

// UpdateDocRequest is the body of PATCH /api/docs/{id}. A nil field is left
// unchanged. BaseRevision is the revision the change was made against.
//
//upstream:type UpdateDocRequest
type UpdateDocRequest struct {
	Title        *string `json:"title,omitempty"`
	Content      *string `json:"content,omitempty"`
	BaseRevision int64   `json:"base_revision"`
}

// MoveDocRequest is the body of POST /api/docs/{id}/move. A nil FolderID
// moves the doc to the top level.
//
//upstream:type MoveDocRequest
type MoveDocRequest struct {
	FolderID *DocFolderID `json:"folder_id"`
}

// DocsService is the /api/docs endpoints. Reach it as Client.Docs.
//
// A personal access token cannot delete a doc: the server allows that to
// people signed in to the app only.
type DocsService struct {
	client *Client
}

func docPath(id DocID) string {
	return "/api/docs/" + url.PathEscape(string(id))
}

// List returns every doc in the workspace, without content.
//
// GET /api/docs
//
//upstream:handler ListDocTree
func (s *DocsService) List(ctx context.Context) ([]DocSummary, error) {
	var tree struct {
		Docs []DocSummary `json:"docs"`
	}
	if err := s.client.do(ctx, http.MethodGet, "/api/docs", nil, &tree); err != nil {
		return nil, fmt.Errorf("list docs: %w", err)
	}
	return tree.Docs, nil
}

// Get returns one doc with its saved content. Text people are typing in the
// app and have not saved yet is not included. An unknown ID is a 404
// (IsNotFound).
//
// GET /api/docs/{id}
//
//upstream:handler GetDoc
func (s *DocsService) Get(ctx context.Context, id DocID) (*Doc, error) {
	var doc Doc
	if err := s.client.do(ctx, http.MethodGet, docPath(id), nil, &doc); err != nil {
		return nil, fmt.Errorf("get doc %q: %w", id, err)
	}
	return &doc, nil
}

// Create creates a doc and returns it.
//
// POST /api/docs
//
//upstream:handler CreateDoc
func (s *DocsService) Create(ctx context.Context, request CreateDocRequest) (*Doc, error) {
	var doc Doc
	if err := s.client.do(ctx, http.MethodPost, "/api/docs", request, &doc); err != nil {
		return nil, fmt.Errorf("create doc %q: %w", request.Title, err)
	}
	return &doc, nil
}

// Update changes the non-nil fields of request and returns the doc. A
// BaseRevision that is not the doc's current revision is a 409 with code
// "revision_conflict". When the server runs the live editing service, it
// instead merges new content with the changes made since (DocWrite.Merged),
// or answers 409 when they conflict, and a title-only update is applied
// whatever the revision.
//
// PATCH /api/docs/{id}
//
//upstream:handler UpdateDoc
//upstream:func writeRevisionConflict
func (s *DocsService) Update(ctx context.Context, id DocID, request UpdateDocRequest) (*DocWrite, error) {
	var doc DocWrite
	if err := s.client.do(ctx, http.MethodPatch, docPath(id), request, &doc); err != nil {
		return nil, fmt.Errorf("update doc %q: %w", id, err)
	}
	return &doc, nil
}

// Move moves a doc into another folder and returns it without its content.
//
// POST /api/docs/{id}/move
//
//upstream:handler MoveDoc
func (s *DocsService) Move(ctx context.Context, id DocID, request MoveDocRequest) (*DocSummary, error) {
	var doc DocSummary
	if err := s.client.do(ctx, http.MethodPost, docPath(id)+"/move", request, &doc); err != nil {
		return nil, fmt.Errorf("move doc %q: %w", id, err)
	}
	return &doc, nil
}
