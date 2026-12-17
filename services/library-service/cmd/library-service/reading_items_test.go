package main

import (
	"testing"
)

func TestValidateReadingItemInput(t *testing.T) {
	tests := []struct {
		name    string
		input   ReadingItemInput
		wantErr bool
	}{
		{
			name: "valid book",
			input: ReadingItemInput{
				ItemType: "book",
				Title:    "Test Book",
				Authors:  "Test Author",
				Status:   "want_to_read",
			},
			wantErr: false,
		},
		{
			name: "valid article",
			input: ReadingItemInput{
				ItemType: "article",
				Title:    "Test Article",
				Authors:  "Test Author",
				Status:   "currently_reading",
			},
			wantErr: false,
		},
		{
			name: "invalid item type",
			input: ReadingItemInput{
				ItemType: "invalid",
				Title:    "Test",
				Authors:  "Test",
				Status:   "want_to_read",
			},
			wantErr: true,
		},
		{
			name: "invalid status",
			input: ReadingItemInput{
				ItemType: "book",
				Title:    "Test",
				Authors:  "Test",
				Status:   "invalid",
			},
			wantErr: true,
		},
		{
			name: "empty title",
			input: ReadingItemInput{
				ItemType: "book",
				Title:    "   ",
				Authors:  "Test",
				Status:   "want_to_read",
			},
			wantErr: true,
		},
		{
			name: "empty authors",
			input: ReadingItemInput{
				ItemType: "book",
				Title:    "Test",
				Authors:  "",
				Status:   "want_to_read",
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateReadingItemInput(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateReadingItemInput() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
