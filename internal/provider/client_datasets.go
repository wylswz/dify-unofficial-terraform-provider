// Copyright Dify Corp. 2025
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/wylswz/dify-unofficial-terraform-provider/internal/difyapi"
)

// ---------------------------------------------------------------------------
// Datasets (workspaces/{ws}/datasets)
// ---------------------------------------------------------------------------

// Dataset is a knowledge base in the workspace.
type Dataset struct {
	ID                     string
	Name                   string
	Description            string
	IndexingTechnique      string
	Permission             string
	Provider               string
	EmbeddingModel         string
	EmbeddingModelProvider string
	RetrievalModel         json.RawMessage
	ExternalKnowledgeAPIId string
	ExternalKnowledgeId    string
	CreatedAt              int64
	UpdatedAt              int64
}

// DatasetCreateRequest is the payload for POST /datasets.
type DatasetCreateRequest struct {
	Name                   string
	Description            string
	IndexingTechnique      *string
	Permission             *string
	Provider               *string
	ExternalKnowledgeAPIId *string
	ExternalKnowledgeId    *string
	RetrievalModel         *json.RawMessage
	EmbeddingModel         *string
	EmbeddingModelProvider *string
	SummaryIndexSetting    *json.RawMessage
}

// DatasetUpdateRequest is the payload for PATCH /datasets/{id}. Indexing and
// provider settings are creation-only and are not accepted here.
type DatasetUpdateRequest struct {
	Name                   *string
	Description            *string
	Permission             *string
	RetrievalModel         *json.RawMessage
	ExternalRetrievalModel *json.RawMessage
	ExternalKnowledgeId    *string
	ExternalKnowledgeAPIId *string
}

func rawJSONToMapPtr(raw *json.RawMessage) (*map[string]any, error) {
	if raw == nil || len(*raw) == 0 {
		return nil, nil
	}
	var m map[string]any
	if err := json.Unmarshal(*raw, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

func mapPtrToRawJSON(m *map[string]any) json.RawMessage {
	if m == nil {
		return nil
	}
	b, err := json.Marshal(*m)
	if err != nil {
		return nil
	}
	return b
}

func datasetFromResponse(r difyapi.DatasetResponse) Dataset {
	return Dataset{
		ID:                     r.Id,
		Name:                   r.Name,
		Description:            derefStr(r.Description),
		IndexingTechnique:      derefStr(r.IndexingTechnique),
		Permission:             r.Permission,
		Provider:               r.Provider,
		EmbeddingModel:         derefStr(r.EmbeddingModel),
		EmbeddingModelProvider: derefStr(r.EmbeddingModelProvider),
		RetrievalModel:         mapPtrToRawJSON(r.RetrievalModel),
		ExternalKnowledgeAPIId: derefStr(r.ExternalKnowledgeApiId),
		ExternalKnowledgeId:    derefStr(r.ExternalKnowledgeId),
		CreatedAt:              int64(r.CreatedAt),
		UpdatedAt:              int64(r.UpdatedAt),
	}
}

func datasetFromDetailResponse(r difyapi.DatasetDetailResponse) Dataset {
	return Dataset{
		ID:                     r.Id,
		Name:                   r.Name,
		Description:            derefStr(r.Description),
		IndexingTechnique:      derefStr(r.IndexingTechnique),
		Permission:             r.Permission,
		Provider:               r.Provider,
		EmbeddingModel:         derefStr(r.EmbeddingModel),
		EmbeddingModelProvider: derefStr(r.EmbeddingModelProvider),
		RetrievalModel:         mapPtrToRawJSON(r.RetrievalModel),
		ExternalKnowledgeAPIId: derefStr(r.ExternalKnowledgeApiId),
		ExternalKnowledgeId:    derefStr(r.ExternalKnowledgeId),
		CreatedAt:              int64(r.CreatedAt),
		UpdatedAt:              int64(r.UpdatedAt),
	}
}

// CreateDataset creates a knowledge base (201 with the dataset payload).
func (c *DifyClient) CreateDataset(ctx context.Context, req DatasetCreateRequest) (*Dataset, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	retrievalModel, err := rawJSONToMapPtr(req.RetrievalModel)
	if err != nil {
		return nil, fmt.Errorf("invalid retrieval_model JSON: %w", err)
	}

	body := difyapi.PostDatasetsApiJSONRequestBody{
		Name:                   req.Name,
		Description:            optStrPtr(req.Description),
		ExternalKnowledgeApiId: req.ExternalKnowledgeAPIId,
		ExternalKnowledgeId:    req.ExternalKnowledgeId,
		RetrievalModel:         retrievalModel,
		EmbeddingModel:         req.EmbeddingModel,
		EmbeddingModelProvider: req.EmbeddingModelProvider,
	}
	if req.IndexingTechnique != nil {
		it := difyapi.DatasetIndexingTechnique(*req.IndexingTechnique)
		body.IndexingTechnique = &it
	}
	if req.Permission != nil {
		p := difyapi.DatasetPermission(*req.Permission)
		body.Permission = &p
	}
	if req.Provider != nil {
		p := difyapi.DatasetProvider(*req.Provider)
		body.Provider = &p
	}

	resp, err := api.PostDatasetsApiWithResponse(ctx, c.WorkspaceID, body)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON201 == nil {
		return nil, fmt.Errorf("unexpected empty body from create dataset")
	}
	ds := datasetFromResponse(*resp.JSON201)
	return &ds, nil
}

// GetDataset reads one knowledge base by id.
func (c *DifyClient) GetDataset(ctx context.Context, datasetID string) (*Dataset, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.GetDatasetApiWithResponse(ctx, c.WorkspaceID, datasetID)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from GET dataset")
	}
	ds := datasetFromDetailResponse(*resp.JSON200)
	return &ds, nil
}

// UpdateDataset replaces a knowledge base by id.
func (c *DifyClient) UpdateDataset(ctx context.Context, datasetID string, req DatasetUpdateRequest) (*Dataset, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	retrievalModel, err := rawJSONToMapPtr(req.RetrievalModel)
	if err != nil {
		return nil, fmt.Errorf("invalid retrieval_model JSON: %w", err)
	}
	extRetrievalModel, err := rawJSONToMapPtr(req.ExternalRetrievalModel)
	if err != nil {
		return nil, fmt.Errorf("invalid external_retrieval_model JSON: %w", err)
	}

	body := difyapi.PatchDatasetApiJSONRequestBody{
		Name:                   req.Name,
		Description:            req.Description,
		RetrievalModel:         retrievalModel,
		ExternalRetrievalModel: extRetrievalModel,
		ExternalKnowledgeId:    req.ExternalKnowledgeId,
		ExternalKnowledgeApiId: req.ExternalKnowledgeAPIId,
	}
	if req.Permission != nil {
		p := difyapi.DatasetPermission(*req.Permission)
		body.Permission = &p
	}

	resp, err := api.PatchDatasetApiWithResponse(ctx, c.WorkspaceID, datasetID, body)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from PATCH dataset")
	}
	ds := datasetFromDetailResponse(*resp.JSON200)
	return &ds, nil
}

// DeleteDataset deletes a knowledge base by id.
func (c *DifyClient) DeleteDataset(ctx context.Context, datasetID string) error {
	api, err := c.apiClient()
	if err != nil {
		return err
	}

	resp, err := api.DeleteDatasetApiWithResponse(ctx, c.WorkspaceID, datasetID)
	if err != nil {
		return err
	}
	return checkStatus(resp.StatusCode(), resp.Body)
}

// ListDatasets returns all accessible knowledge bases in the workspace,
// optionally filtered by a name substring query, following server pagination.
func (c *DifyClient) ListDatasets(ctx context.Context, query string) ([]Dataset, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	var all []Dataset
	limit := 100
	for page := 1; ; page++ {
		p := page
		resp, err := api.GetDatasetsApiWithResponse(ctx, c.WorkspaceID, &difyapi.GetDatasetsApiParams{
			Page:  &p,
			Limit: &limit,
			Query: optStrPtr(query),
		})
		if err != nil {
			return nil, err
		}
		if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
			return nil, err
		}
		if resp.JSON200 == nil {
			return all, nil
		}
		for _, d := range resp.JSON200.Data {
			all = append(all, datasetFromResponse(d))
		}
		if !resp.JSON200.HasMore {
			return all, nil
		}
	}
}

// ListDatasetIDs returns every knowledge base id in the workspace, following
// pagination.
func (c *DifyClient) ListDatasetIDs(ctx context.Context) ([]string, error) {
	datasets, err := c.ListDatasets(ctx, "")
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(datasets))
	for _, d := range datasets {
		ids = append(ids, d.ID)
	}
	return ids, nil
}

// ---------------------------------------------------------------------------
// Documents (workspaces/{ws}/datasets/{dataset_id}/documents)
// ---------------------------------------------------------------------------

// Document is one document in a knowledge base.
type Document struct {
	ID                  string
	DatasetID           string
	Name                string
	DataSourceType      string
	DocumentProcessRule json.RawMessage
	CreatedAt           int64
	CompletedAt         *int64
	UpdatedAt           int64
	Error               string
	Enabled             bool
	Archived            bool
	DisplayStatus       string
	DocForm             string
	DocLanguage         string
}

func documentFromResponse(r difyapi.DocumentResponse) Document {
	var createdAt, updatedAt int64
	if r.CreatedAt != nil {
		createdAt = int64(*r.CreatedAt)
	}
	if r.UpdatedAt != nil {
		updatedAt = int64(*r.UpdatedAt)
	}
	var displayStatus string
	if r.DisplayStatus != nil {
		displayStatus = string(*r.DisplayStatus)
	}
	return Document{
		ID:                  r.Id,
		DatasetID:           r.DatasetId,
		Name:                r.Name,
		DataSourceType:      derefStr(r.DataSourceType),
		DocumentProcessRule: mapPtrToRawJSON(r.DocumentProcessRule),
		CreatedAt:           createdAt,
		CompletedAt:         intPtrToInt64Ptr(r.CompletedAt),
		UpdatedAt:           updatedAt,
		Error:               derefStr(r.Error),
		Enabled:             r.Enabled,
		Archived:            r.Archived,
		DisplayStatus:       displayStatus,
		DocForm:             derefStr(r.DocForm),
		DocLanguage:         derefStr(r.DocLanguage),
	}
}

// DocumentCreateRequest is the payload for POST /datasets/{dataset_id}/documents:createByText.
type DocumentCreateRequest struct {
	Name                   string
	Text                   string
	ProcessRule            *json.RawMessage
	DocForm                *string
	DocLanguage            *string
	IndexingTechnique      *string
	RetrievalModel         *json.RawMessage
	EmbeddingModel         *string
	EmbeddingModelProvider *string
}

// DocumentUpdateRequest is the payload for POST /datasets/{dataset_id}/documents/{document_id}:updateByText.
type DocumentUpdateRequest struct {
	Name        *string
	Text        *string
	ProcessRule *json.RawMessage
	DocForm     *string
}

// DocumentAndBatch is the response of create-by-text.
type DocumentAndBatch struct {
	Document Document
	Batch    string
}

// DocumentUpdateResponse is the response of update-by-text.
type DocumentUpdateResponse struct {
	Document Document
}

// CreateDocument creates a document from text (200 with document + batch).
func (c *DifyClient) CreateDocument(ctx context.Context, datasetID string, req DocumentCreateRequest) (*DocumentAndBatch, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	processRule, err := rawJSONToMapPtr(req.ProcessRule)
	if err != nil {
		return nil, fmt.Errorf("invalid process_rule JSON: %w", err)
	}
	retrievalModel, err := rawJSONToMapPtr(req.RetrievalModel)
	if err != nil {
		return nil, fmt.Errorf("invalid retrieval_model JSON: %w", err)
	}

	body := difyapi.PostDocumentCreateByTextApiJSONRequestBody{
		Name:                   req.Name,
		Text:                   req.Text,
		ProcessRule:            processRule,
		DocLanguage:            req.DocLanguage,
		RetrievalModel:         retrievalModel,
		EmbeddingModel:         req.EmbeddingModel,
		EmbeddingModelProvider: req.EmbeddingModelProvider,
	}
	if req.DocForm != nil {
		df := difyapi.DocumentForm(*req.DocForm)
		body.DocForm = &df
	}
	if req.IndexingTechnique != nil {
		it := difyapi.DatasetIndexingTechnique(*req.IndexingTechnique)
		body.IndexingTechnique = &it
	}

	resp, err := api.PostDocumentCreateByTextApiWithResponse(ctx, c.WorkspaceID, datasetID, body)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from create document")
	}
	return &DocumentAndBatch{
		Document: documentFromResponse(resp.JSON200.Document),
		Batch:    resp.JSON200.Batch,
	}, nil
}

// GetDocument reads one document by id within a dataset.
func (c *DifyClient) GetDocument(ctx context.Context, datasetID, documentID string) (*Document, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.GetDatasetDocumentApiWithResponse(ctx, c.WorkspaceID, datasetID, documentID)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from GET document")
	}
	doc := documentFromResponse(*resp.JSON200)
	return &doc, nil
}

// UpdateDocument updates a document's text/config by id within a dataset.
func (c *DifyClient) UpdateDocument(ctx context.Context, datasetID, documentID string, req DocumentUpdateRequest) (*DocumentUpdateResponse, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	processRule, err := rawJSONToMapPtr(req.ProcessRule)
	if err != nil {
		return nil, fmt.Errorf("invalid process_rule JSON: %w", err)
	}

	body := difyapi.PostDocumentUpdateByTextApiJSONRequestBody{
		Name:        req.Name,
		Text:        req.Text,
		ProcessRule: processRule,
	}
	if req.DocForm != nil {
		df := difyapi.DocumentForm(*req.DocForm)
		body.DocForm = &df
	}

	resp, err := api.PostDocumentUpdateByTextApiWithResponse(ctx, c.WorkspaceID, datasetID, documentID, body)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from update document")
	}
	return &DocumentUpdateResponse{
		Document: documentFromResponse(resp.JSON200.Document),
	}, nil
}

// DeleteDocument deletes a document by id within a dataset.
func (c *DifyClient) DeleteDocument(ctx context.Context, datasetID, documentID string) error {
	api, err := c.apiClient()
	if err != nil {
		return err
	}

	resp, err := api.DeleteDatasetDocumentApiWithResponse(ctx, c.WorkspaceID, datasetID, documentID)
	if err != nil {
		return err
	}
	return checkStatus(resp.StatusCode(), resp.Body)
}

// ListDocuments returns every document in a dataset, following pagination.
func (c *DifyClient) ListDocuments(ctx context.Context, datasetID string) ([]Document, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	var all []Document
	limit := 100
	for page := 1; ; page++ {
		p := page
		resp, err := api.GetDatasetDocumentsApiWithResponse(ctx, c.WorkspaceID, datasetID, &difyapi.GetDatasetDocumentsApiParams{
			Page:  &p,
			Limit: &limit,
		})
		if err != nil {
			return nil, err
		}
		if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
			return nil, err
		}
		if resp.JSON200 == nil {
			return all, nil
		}
		for _, d := range resp.JSON200.Data {
			all = append(all, documentFromResponse(d))
		}
		if !resp.JSON200.HasMore {
			return all, nil
		}
	}
}

// DocumentIndexingStatus is the response of GET /datasets/{dataset_id}/document-batches/<batch>.
type DocumentIndexingStatus struct {
	Batch         string
	DisplayStatus string
	Error         string
	Documents     []DocumentBatchStatus
}

// DocumentBatchStatus is one row of a document batch's indexing status.
type DocumentBatchStatus struct {
	ID                string
	DisplayStatus     string
	Error             string
	CompletedSegments *int
	TotalSegments     *int
}

// GetDocumentIndexingStatus returns the indexing status of a document batch.
func (c *DifyClient) GetDocumentIndexingStatus(ctx context.Context, datasetID, batch string) (*DocumentIndexingStatus, error) {
	api, err := c.apiClient()
	if err != nil {
		return nil, err
	}

	resp, err := api.GetDocumentBatchIndexingStatusApiWithResponse(ctx, c.WorkspaceID, datasetID, batch)
	if err != nil {
		return nil, err
	}
	if err := checkStatus(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, fmt.Errorf("unexpected empty body from GET document indexing status")
	}
	docs := make([]DocumentBatchStatus, 0, len(resp.JSON200.Documents))
	for _, d := range resp.JSON200.Documents {
		var status string
		if d.DisplayStatus != nil {
			status = string(*d.DisplayStatus)
		}
		docs = append(docs, DocumentBatchStatus{
			ID:                d.Id,
			DisplayStatus:     status,
			Error:             derefStr(d.Error),
			CompletedSegments: d.CompletedSegments,
			TotalSegments:     d.TotalSegments,
		})
	}
	return &DocumentIndexingStatus{
		Batch:         resp.JSON200.Batch,
		DisplayStatus: string(resp.JSON200.DisplayStatus),
		Error:         derefStr(resp.JSON200.Error),
		Documents:     docs,
	}, nil
}

// indexingStatus maps the API's public display status onto the Terraform
// attribute's historical vocabulary, where an indexing failure is "failed".
func indexingStatus(displayStatus string) string {
	if displayStatus == "error" {
		return "failed"
	}
	return displayStatus
}

// WaitForDocumentIndexing blocks until the document's indexing reaches
// "available" or "failed", honouring ctx cancellation and the given timeout.
func (c *DifyClient) WaitForDocumentIndexing(ctx context.Context, datasetID, documentID string, timeout, interval time.Duration) (*Document, error) {
	deadline := time.Now().Add(timeout)
	for {
		doc, err := c.GetDocument(ctx, datasetID, documentID)
		if err != nil {
			return nil, err
		}

		switch indexingStatus(doc.DisplayStatus) {
		case "available":
			return doc, nil
		case "failed":
			return nil, fmt.Errorf("document indexing failed: %s", doc.Error)
		}

		if !time.Now().Before(deadline) {
			return nil, fmt.Errorf("document indexing did not finish within %s", timeout)
		}

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(interval):
		}
	}
}
