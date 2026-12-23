# Website

The home page of Versebay, written with TanStack Start and Solid. It's prerendered into static files at build time and deployed to Cloudflare (Workers static assets, no Worker script).

```bash
bun install          # at the root of the repository
bun run dev          # http://localhost:3000
bun run build        # into website/dist/client
bun run deploy       # build, and deploy with wrangler
```

The download page fetches the latest release from [chinnsenn/mygo-music](https://github.com/chinnsenn/mygo-music) at build time, so deploy again after publishing a release. A 404 means no release has been published. The build continues, omits the download grid and links to the repository's build instructions. Only platforms with matching release assets appear, and the all-releases link appears only when a release exists. Install new Versebay versions manually. Set `GH_TOKEN` or `GITHUB_TOKEN` for the API's rate limit, or to read the releases while the repository is private. The Cloudflare project is `versebay`.
