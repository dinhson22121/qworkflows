package infrastructure

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dinhson22121/qworkflows/internal/qgateruns/domain"
)

const (
	defaultTimeout   = 3 * time.Second
	maxResponseBytes = 2 << 20
	runsPath         = "/api/runs"
)

type HTTPRunSource struct {
	baseURL string
	auth    Auth
	client  *http.Client
}

func NewHTTPRunSource(baseURL string, auth Auth, client *http.Client) *HTTPRunSource {
	if client == nil {
		client = &http.Client{Timeout: defaultTimeout}
	}
	return &HTTPRunSource{
		baseURL: strings.TrimRight(baseURL, "/"),
		auth:    auth,
		client:  client,
	}
}

func (s *HTTPRunSource) ListRuns(ctx context.Context) ([]domain.Run, error) {
	var body listResponse
	if err := s.getJSON(ctx, s.baseURL+runsPath, &body); err != nil {
		return nil, err
	}
	runs := make([]domain.Run, 0, len(body.Items))
	for _, item := range body.Items {
		runs = append(runs, item.toDomain())
	}
	return runs, nil
}

func (s *HTTPRunSource) GetDetail(ctx context.Context, id int64) (domain.Detail, error) {
	var body detailDTO
	endpoint := s.baseURL + runsPath + "/" + strconv.FormatInt(id, 10)
	if err := s.getJSON(ctx, endpoint, &body); err != nil {
		return domain.Detail{}, err
	}
	return body.toDomain(), nil
}

func (s *HTTPRunSource) getJSON(ctx context.Context, endpoint string, target any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return fmt.Errorf("build qgate request: %w", err)
	}
	s.auth.apply(req.Header)
	req.Header.Set("Accept", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("call qgate: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("qgate returned status %d", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(target); err != nil {
		return fmt.Errorf("decode qgate response: %w", err)
	}
	return nil
}
