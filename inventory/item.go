package inventory

import (
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Item struct {
	ID    string  `gorm:"type:uuid;primaryKey" json:"id" format:"uuid" example:"550e8400-e29b-41d4-a716-446655440000"`
	Name  string  `json:"name" example:"Laptop"`
	Stock int     `json:"stock" example:"10"`
	Price float64 `gorm:"type:numeric(12,2)" json:"price" example:"999.99"`
}

func (item *Item) BeforeCreate(_ *gorm.DB) error {
	if item.ID == "" {
		item.ID = uuid.NewString()
	}
	return nil
}
