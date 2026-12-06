package client

import (
	"bytes"
	"context"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/url"
)

// File is an uploaded file, as the server returns it. The server calls it an
// attachment.
//
// Only the fields the provider needs are decoded.
//
//upstream:type AttachmentResponse
type File struct {
	// ID is the file's UUID. The server returns "" when it stored the bytes
	// but failed to record them.
	ID FileID `json:"id"`
	// Filename is the name the file was uploaded with.
	Filename string `json:"filename"`
	// URL is where the stored object lives. For an upload not attached to an
	// issue, comment or chat, it is the value to use as an avatar URL.
	URL string `json:"url"`
	// ContentType is what the server detected from the bytes and the
	// filename extension.
	ContentType string `json:"content_type"`
	// SizeBytes is the size of the stored file.
	SizeBytes int64 `json:"size_bytes"`
}

// FilesService is the file upload endpoints. Reach it as Client.Files.
type FilesService struct {
	client *Client
}

func filePath(id FileID) string {
	return "/api/attachments/" + url.PathEscape(string(id))
}

// Upload stores content as a new file in the workspace and returns it. The
// file is not attached to anything, which is what an avatar needs.
//
// The body is a multipart form holding the content in the field "file".
//
// POST /api/upload-file
//
//upstream:handler UploadFile
func (s *FilesService) Upload(ctx context.Context, filename string, content []byte) (*File, error) {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", filename)
	if err != nil {
		return nil, fmt.Errorf("upload file %q: %w", filename, err)
	}
	if _, err := part.Write(content); err != nil {
		return nil, fmt.Errorf("upload file %q: %w", filename, err)
	}
	if err := form.Close(); err != nil {
		return nil, fmt.Errorf("upload file %q: %w", filename, err)
	}

	request := rawRequest{
		method:      http.MethodPost,
		path:        "/api/upload-file",
		contentType: form.FormDataContentType(),
		body:        body.Bytes(),
	}
	var file File
	if err := s.client.send(ctx, request, &file); err != nil {
		return nil, fmt.Errorf("upload file %q: %w", filename, err)
	}
	if file.ID == "" {
		return nil, fmt.Errorf("upload file %q: the server stored the file at %s but did not record it, so it cannot be managed", filename, file.URL)
	}
	return &file, nil
}

// Get returns one file by UUID. An unknown ID is a 404 (IsNotFound).
//
// GET /api/attachments/{id}
//
//upstream:handler GetAttachmentByID
func (s *FilesService) Get(ctx context.Context, id FileID) (*File, error) {
	var file File
	if err := s.client.do(ctx, http.MethodGet, filePath(id), nil, &file); err != nil {
		return nil, fmt.Errorf("get file %q: %w", id, err)
	}
	return &file, nil
}

// Delete deletes a file and its stored object. Only its uploader or a
// workspace admin may. An unknown ID is a 404 (IsNotFound).
//
// DELETE /api/attachments/{id}
//
//upstream:handler DeleteAttachment
func (s *FilesService) Delete(ctx context.Context, id FileID) error {
	if err := s.client.do(ctx, http.MethodDelete, filePath(id), nil, nil); err != nil {
		return fmt.Errorf("delete file %q: %w", id, err)
	}
	return nil
}
