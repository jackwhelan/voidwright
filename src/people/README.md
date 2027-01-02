# Pictures of the people who write

Put one square picture here for each person in `server/internal/catalog/data/people.json`, named by their id: `maren.webp`, `rook.webp`, `ilse.webp`, `sethi.webp` and `tully.webp`. The game finds them by itself. Without one it shows the first letter of the name.

Keep them at 512 x 512 pixels and under about 60 KB, because every app and every visit loads them:

```sh
cwebp -resize 512 512 -q 82 maren.png -o maren.webp
```
