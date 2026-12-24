package inventory

import (
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Item struct {
	ID    string  `gorm:"type:uuid;primaryKey" json:"id"`
	Name  string  `json:"name"`
	Stock int     `json:"stock"`
	Price float64 `gorm:"type:numeric(12,2)" json:"price"`
}

func (item *Item) BeforeCreate(_ *gorm.DB) error {
	if item.ID == "" {
		item.ID = uuid.NewString()
	}
	return nil
}
