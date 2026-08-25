package journal

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/wyw14/cry-125/internal/model"
)

type PressureProof struct {
	Revision       string               `json:"revision"`
	CavernID       string               `json:"cavern_id"`
	OperationID    string               `json:"operation_id"`
	PolicyRevision string               `json:"policy_revision"`
	CreatedAt      time.Time            `json:"created_at"`
	Thermal        model.ThermalState   `json:"thermal"`
	Observations   []model.Observation  `json:"observations"`
	Quorum         model.PressureQuorum `json:"quorum"`
}

func NewPressureProof(cavernID, operationID, policyRevision string, thermal model.ThermalState, observations []model.Observation, quorum model.PressureQuorum, now time.Time) PressureProof {
	cloned := append([]model.Observation(nil), observations...)
	return PressureProof{
		Revision:       uuid.NewString(),
		CavernID:       cavernID,
		OperationID:    operationID,
		PolicyRevision: policyRevision,
		CreatedAt:      now.UTC(),
		Thermal:        thermal,
		Observations:   cloned,
		Quorum:         quorum,
	}
}

func (p PressureProof) Validate() error {
	if _, err := uuid.Parse(p.Revision); err != nil {
		return fmt.Errorf("invalid proof revision: %w", err)
	}
	if p.CavernID == "" || p.OperationID == "" || p.PolicyRevision == "" {
		return fmt.Errorf("proof ownership is incomplete")
	}
	if p.CreatedAt.IsZero() {
		return fmt.Errorf("proof creation time is required")
	}
	if err := p.Thermal.Validate(); err != nil {
		return fmt.Errorf("proof thermal state: %w", err)
	}
	if !p.Quorum.Satisfied {
		return fmt.Errorf("proof quorum is not satisfied")
	}
	return nil
}

type ProofWriter interface {
	SavePressureProof(PressureProof) error
}

type EvidenceStore struct {
	mu   sync.Mutex
	root string
}

func NewEvidenceStore(root string) (*EvidenceStore, error) {
	path := filepath.Join(root, "proofs")
	if err := os.MkdirAll(path, 0o755); err != nil {
		return nil, fmt.Errorf("create evidence root: %w", err)
	}
	return &EvidenceStore{root: path}, nil
}

func (s *EvidenceStore) SavePressureProof(proof PressureProof) error {
	if err := proof.Validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(proof, "", "  ")
	if err != nil {
		return fmt.Errorf("encode pressure proof: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	target := filepath.Join(s.root, proof.Revision+".json")
	temp := target + ".tmp"
	if err := os.WriteFile(temp, append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("write pressure proof: %w", err)
	}
	file, err := os.OpenFile(temp, os.O_RDWR, 0)
	if err != nil {
		os.Remove(temp)
		return fmt.Errorf("open pressure proof for sync: %w", err)
	}
	if err := file.Sync(); err != nil {
		file.Close()
		os.Remove(temp)
		return fmt.Errorf("sync pressure proof: %w", err)
	}
	if err := file.Close(); err != nil {
		os.Remove(temp)
		return fmt.Errorf("close pressure proof: %w", err)
	}
	if err := os.Rename(temp, target); err != nil {
		os.Remove(temp)
		return fmt.Errorf("commit pressure proof: %w", err)
	}
	return nil
}

func (s *EvidenceStore) LoadPressureProof(revision string) (PressureProof, error) {
	if _, err := uuid.Parse(revision); err != nil {
		return PressureProof{}, fmt.Errorf("invalid proof revision: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(filepath.Join(s.root, revision+".json"))
	if err != nil {
		return PressureProof{}, fmt.Errorf("read pressure proof: %w", err)
	}
	var proof PressureProof
	if err := json.Unmarshal(data, &proof); err != nil {
		return PressureProof{}, fmt.Errorf("decode pressure proof: %w", err)
	}
	if err := proof.Validate(); err != nil {
		return PressureProof{}, err
	}
	return proof, nil
}

func (s *EvidenceStore) Root() string {
	return s.root
}
