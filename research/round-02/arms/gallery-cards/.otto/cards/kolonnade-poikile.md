# Poikile (kolonnade/poikile)
Private photo and file storage for Go web apps: image processing, storage on S3 or local disk, authorized serving. MIT. Release v0.1.0, commit 9045556303c6cfa494a13de609abb0e5b2bc9e20. Early (0.x). Keywords: storage, images, uploads.
Install: go get github.com/Kolonnade/Poikile@v0.1.0
Use when: people upload private photos and your app decides who may see them. It turns photos upright, removes metadata, resizes, limits bytes and pixels, and answers every refusal with the same 404.
Avoid when: images are public static files, or you must keep HEIC (not supported).
Guidance: `process.New(kind, image.Config{MaxBytes, Variants}, workers)` builds the pipeline. Put the upload at `store.IncomingKey(uploadID)`, then `Pipeline.Run` writes each variant to `store.ObjectKey(kind, assetID, variant)`. `serve.New` returns the handler and asks your `Resolver` who may see an asset. `store/fs` keeps files on disk.
Pitfalls: ids must be UUIDs, and buckets are one per owner, named with `bucket.Name` (its kind is 1 to 3 lowercase letters). The handler reads the variant from `?size=` and the id from the path value `id`. `Asset.Size` must be set or it answers 404. `Asset.ETag` is given without quotes. Run `go mod tidy` after importing.
