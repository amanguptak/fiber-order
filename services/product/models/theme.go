package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Theme struct {
	ID          uuid.UUID `json:"id" gorm:"type:uuid;primaryKey"`
	Name        string    `json:"name" gorm:"type:varchar(100);not null;index"`
	Description string    `json:"description" gorm:"type:text"`
	Price       float64   `json:"price" gorm:"type:decimal(10,2);not null"`
	Currency    string    `json:"currency" gorm:"type:varchar(3);default:'USD'"`
	IsPremium   bool      `json:"is_premium" gorm:"default:false;index"`
	PreviewURL  string    `json:"preview_url" gorm:"type:varchar(512)"`
	Category    string    `json:"category" gorm:"type:varchar(50);index"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (t *Theme) BeforeCreate(tx *gorm.DB) error {
	if t.ID == uuid.Nil {
		t.ID = uuid.New()
	}
	return nil
}

func (Theme) TableName() string {
	return "themes"
}
