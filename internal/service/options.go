package service

import (
	"fmt"

	"github.com/wyw14/cry-125/internal/journal"
)

type appOptions struct {
	proofWriter journal.ProofWriter
}

type Option func(*appOptions) error

func WithProofWriter(writer journal.ProofWriter) Option {
	return func(options *appOptions) error {
		if writer == nil {
			return fmt.Errorf("proof writer cannot be nil")
		}
		options.proofWriter = writer
		return nil
	}
}

func resolveOptions(options []Option) (appOptions, error) {
	resolved := appOptions{}
	for _, option := range options {
		if option == nil {
			return appOptions{}, fmt.Errorf("app option cannot be nil")
		}
		if err := option(&resolved); err != nil {
			return appOptions{}, err
		}
	}
	return resolved, nil
}
