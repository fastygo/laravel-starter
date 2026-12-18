package seeders

import (
	"context"
	"os"

	laravel "go.laravel.com"

	"app/internal/auth"
	"app/internal/entity"
)

// All lists the seeders run by db:seed.
var All = []laravel.Seeder{{Name: "DatabaseSeeder", Run: SeedAll}}

// SeedAll idempotently seeds the default admin user and Entity v3 starter CMS records.
func SeedAll(ctx context.Context) error {
	loaded := entity.EmbeddedModel()

	adminEmail := os.Getenv("ADMIN_EMAIL")
	if adminEmail == "" {
		adminEmail = "admin@example.com"
	}
	adminPass := os.Getenv("ADMIN_PASSWORD")
	if adminPass == "" {
		adminPass = "password"
	}
	if u, err := auth.FindByEmail(ctx, adminEmail); err != nil {
		return err
	} else if u == nil {
		if _, err := auth.UpsertLocalUser(ctx, adminEmail, "Admin", adminPass, "admin"); err != nil {
			return err
		}
	}

	if col := loaded.Collection("siteSettings"); col != nil {
		if n, err := entity.Count(ctx, col); err != nil {
			return err
		} else if n == 0 {
			if _, err := entity.Create(ctx, loaded, col, map[string]any{
				"siteName":      "Fasty Starter",
				"tagline":       "Entity v3 portable CMS — Rust & Go over one SQL database.",
				"homeUrl":       "https://example.com",
				"defaultLocale": "en",
				"contactEmail":  "hello@example.com",
				"currency":      "USD",
				"shopEnabled":   true,
			}); err != nil {
				return err
			}
		}
	}

	var catID string
	if col := loaded.Collection("categories"); col != nil {
		if n, err := entity.Count(ctx, col); err != nil {
			return err
		} else if n == 0 {
			rec, err := entity.Create(ctx, loaded, col, map[string]any{
				"name": "Engineering", "slug": "engineering", "position": int64(1),
			})
			if err != nil {
				return err
			}
			catID, _ = rec["id"].(string)
		} else if rec, err := entity.FindBy(ctx, col, "slug", "engineering"); err == nil && rec != nil {
			catID, _ = rec["id"].(string)
		}
	}

	var tagID string
	if col := loaded.Collection("tags"); col != nil {
		if n, err := entity.Count(ctx, col); err != nil {
			return err
		} else if n == 0 {
			rec, err := entity.Create(ctx, loaded, col, map[string]any{
				"name": "Entity v3", "slug": "entity-v3",
			})
			if err != nil {
				return err
			}
			tagID, _ = rec["id"].(string)
		} else if rec, err := entity.FindBy(ctx, col, "slug", "entity-v3"); err == nil && rec != nil {
			tagID, _ = rec["id"].(string)
		}
	}

	if col := loaded.Collection("pages"); col != nil {
		if n, err := entity.Count(ctx, col); err != nil {
			return err
		} else if n == 0 {
			if _, err := entity.Create(ctx, loaded, col, map[string]any{
				"title":       "About",
				"slug":        "about",
				"bodyMd":      "# About\n\nBuilt on **smarty-cab/entity v3** — real SQL tables, canonical fingerprint v3, and 1:1 Rust/Go parity.",
				"status":      "published",
				"publishedAt": entity.NowUTC(),
				"seo":         map[string]any{"title": "About", "description": "Entity v3 starter CMS"},
			}); err != nil {
				return err
			}
		}
	}

	if col := loaded.Collection("posts"); col != nil {
		if n, err := entity.Count(ctx, col); err != nil {
			return err
		} else if n == 0 {
			tagsArr := []any{}
			if tagID != "" {
				tagsArr = append(tagsArr, tagID)
			}
			var catVal any
			if catID != "" {
				catVal = catID
			}
			if _, err := entity.Create(ctx, loaded, col, map[string]any{
				"title":       "Welcome to Entity v3 Starter",
				"slug":        "welcome-to-entity-v3",
				"excerpt":     "One portable SQL model shared natively between Rust and Go with zero migrations.",
				"bodyMd":      "## Single Source of Truth\n\nEvery collection in starter-cms.entity.json is a real SQL table with portable CHECK constraints and canonical fingerprint v3.",
				"categoryId":  catVal,
				"tags":        tagsArr,
				"status":      "published",
				"featured":    true,
				"publishedAt": entity.NowUTC(),
			}); err != nil {
				return err
			}
		}
	}

	var pcatID string
	if col := loaded.Collection("productCategories"); col != nil {
		if n, err := entity.Count(ctx, col); err != nil {
			return err
		} else if n == 0 {
			rec, err := entity.Create(ctx, loaded, col, map[string]any{
				"name": "Templates", "slug": "templates", "position": int64(1),
			})
			if err != nil {
				return err
			}
			pcatID, _ = rec["id"].(string)
		}
	}

	if col := loaded.Collection("products"); col != nil {
		if n, err := entity.Count(ctx, col); err != nil {
			return err
		} else if n == 0 {
			var pcatVal any
			if pcatID != "" {
				pcatVal = pcatID
			}
			if _, err := entity.Create(ctx, loaded, col, map[string]any{
				"sku":           "ENT-V3-001",
				"name":          "Entity v3 Starter Kit",
				"slug":          "entity-v3-starter-kit",
				"descriptionMd": "Portable CMS + Shop starter powered by urn:smarty-cab:entity:3.",
				"categoryId":    pcatVal,
				"currency":      "USD",
				"priceMinor":    int64(4900),
				"stock":         int64(100),
				"weightKg":      "0.250",
				"status":        "active",
			}); err != nil {
				return err
			}
		}
	}

	return nil
}
