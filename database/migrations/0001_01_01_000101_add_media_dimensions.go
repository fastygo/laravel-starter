package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// Admin core: the pixel size of an uploaded image (ui8kit/contract media.schema.json width,
// height), read from the file header on upload; null for files uploaded before or not an image.
func init() { register("0001_01_01_000101_add_media_dimensions", addMediaDimensions) }

func addMediaDimensions(ctx context.Context) error {
	for _, c := range []string{"width", "height"} {
		ok, err := schema.HasColumn(ctx, "media", c)
		if err != nil {
			return err
		}
		if ok {
			continue
		}
		if err := schema.Alter(ctx, "media", func(t *schema.Blueprint) { t.BigInteger(c).Nullable() }); err != nil {
			return err
		}
	}
	return nil
}
