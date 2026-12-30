package publicapi

import (
	_ "embed"
	"errors"
	"slices"
	"time"

	"github.com/popcan-app/contracts/bundle"
	"github.com/popcan-app/contracts/internal/reader"
)

const (
	PathModels     = "/v1/models"
	Currency       = "USD"
	Unit           = "micro-dollars per million tokens"
	MaxModelsBytes = 512 << 10

	CacheControl  = "public, max-age=300, stale-if-error=86400"
	AllowOrigin   = "*"
	AllowMethods  = "GET, HEAD"
	AllowHeaders  = "If-None-Match"
	ExposeHeaders = "ETag, Retry-After"
	MaxAge        = 24 * time.Hour
)

var (
	ErrTooLarge = errors.New("publicapi: answer too large")
	ErrAnswer   = errors.New("publicapi: malformed answer")
)

type Models struct {
	Version   int64           `json:"version"`
	ChangedAt time.Time       `json:"changedAt"`
	Currency  string          `json:"currency"`
	Unit      string          `json:"unit"`
	Models    []bundle.Model  `json:"models"`
	Sources   []bundle.Source `json:"sources"`
}

//go:embed openapi.json
var openAPI []byte

func OpenAPI() []byte { return slices.Clone(openAPI) }

func EncodeModels(m bundle.Models) ([]byte, error) {
	if err := m.Validate(); err != nil {
		return nil, err
	}
	return bundle.Marshal(Models{
		Version: m.Version, ChangedAt: m.ChangedAt, Currency: Currency, Unit: Unit, Models: m.List, Sources: m.Sources,
	})
}

func DecodeModels(raw []byte) (bundle.Models, error) {
	if len(raw) > MaxModelsBytes {
		return bundle.Models{}, ErrTooLarge
	}
	var a Models
	if err := reader.Unmarshal(raw, &a); err != nil || a.Currency != Currency || a.Unit != Unit {
		return bundle.Models{}, ErrAnswer
	}
	m := bundle.Models{Version: a.Version, ChangedAt: a.ChangedAt, List: a.Models, Sources: a.Sources}
	if err := m.Settle(); err != nil {
		return bundle.Models{}, err
	}
	return m, nil
}
