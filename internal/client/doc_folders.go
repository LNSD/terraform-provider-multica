package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// DocFolder is a knowledge-base folder, as the server returns it.
//
// Only the fields the provider needs are decoded.
//
//upstream:type DocFolderResponse
type DocFolder struct {
	// ID is the folder's UUID.
	ID DocFolderID `json:"id"`
	// ParentID is the folder holding this one, nil at the top level.
	ParentID *DocFolderID `json:"parent_id"`
	// Title is 1 to 200 characters, trimmed by the server.
	Title string `json:"title"`
}

// CreateDocFolderRequest is the body of POST /api/doc-folders. A nil
// ParentID creates the folder at the top level.
//
//upstream:type CreateDocFolderRequest
type CreateDocFolderRequest struct {
	Title    string       `json:"title"`
	ParentID *DocFolderID `json:"parent_id"`
}

// UpdateDocFolderRequest is the body of PATCH /api/doc-folders/{id}.
//
//upstream:type UpdateDocFolderRequest
type UpdateDocFolderRequest struct {
	Title string `json:"title"`
}

// MoveDocFolderRequest is the body of POST /api/doc-folders/{id}/move. A nil
// ParentID moves the folder to the top level.
//
//upstream:type MoveDocFolderRequest
type MoveDocFolderRequest struct {
	ParentID *DocFolderID `json:"parent_id"`
}

// DocFoldersService is the /api/doc-folders endpoints. Reach it as
// Client.DocFolders.
//
// The server has no endpoint for one folder, so Get lists the workspace's
// doc tree. A personal access token cannot delete a folder.
type DocFoldersService struct {
	client *Client
}

func docFolderPath(id DocFolderID) string {
	return "/api/doc-folders/" + url.PathEscape(string(id))
}

// docTreePath lists the doc tree, folders included.
const docTreePath = "/api/docs"

// List returns every folder in the workspace, nested ones included.
//
// GET /api/docs
//
//upstream:handler ListDocTree
func (s *DocFoldersService) List(ctx context.Context) ([]DocFolder, error) {
	var tree struct {
		Folders []DocFolder `json:"folders"`
	}
	if err := s.client.do(ctx, http.MethodGet, docTreePath, nil, &tree); err != nil {
		return nil, fmt.Errorf("list doc folders: %w", err)
	}
	return tree.Folders, nil
}

// Get returns one folder by UUID. A folder the workspace does not have is a 404 (IsNotFound) built
// by the client. The server has no endpoint that reads one folder, so it lists the doc tree.
func (s *DocFoldersService) Get(ctx context.Context, id DocFolderID) (*DocFolder, error) {
	folders, err := s.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("get doc folder %q: %w", id, err)
	}
	for i := range folders {
		// The server returns a UUID in lower case, whatever case it was sent in.
		if strings.EqualFold(string(folders[i].ID), string(id)) {
			return &folders[i], nil
		}
	}
	return nil, fmt.Errorf("get doc folder %q: %w", id, notFoundInList(docTreePath, "doc folder not found"))
}

// Create creates a folder and returns it.
//
// POST /api/doc-folders
//
//upstream:handler CreateDocFolder
func (s *DocFoldersService) Create(ctx context.Context, request CreateDocFolderRequest) (*DocFolder, error) {
	var folder DocFolder
	if err := s.client.do(ctx, http.MethodPost, "/api/doc-folders", request, &folder); err != nil {
		return nil, fmt.Errorf("create doc folder %q: %w", request.Title, err)
	}
	return &folder, nil
}

// Update renames a folder and returns it.
//
// PATCH /api/doc-folders/{id}
//
//upstream:handler UpdateDocFolder
func (s *DocFoldersService) Update(ctx context.Context, id DocFolderID, request UpdateDocFolderRequest) (*DocFolder, error) {
	var folder DocFolder
	if err := s.client.do(ctx, http.MethodPatch, docFolderPath(id), request, &folder); err != nil {
		return nil, fmt.Errorf("update doc folder %q: %w", id, err)
	}
	return &folder, nil
}

// Move moves a folder under another one and returns it. Moving a folder
// into itself or one of its subfolders is a 400 with code "folder_cycle".
//
// POST /api/doc-folders/{id}/move
//
//upstream:handler MoveDocFolder
func (s *DocFoldersService) Move(ctx context.Context, id DocFolderID, request MoveDocFolderRequest) (*DocFolder, error) {
	var folder DocFolder
	if err := s.client.do(ctx, http.MethodPost, docFolderPath(id)+"/move", request, &folder); err != nil {
		return nil, fmt.Errorf("move doc folder %q: %w", id, err)
	}
	return &folder, nil
}
