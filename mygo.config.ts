// The configuration of the app, which `mygo dev` and `mygo build` evaluate with
// Bun, of the command running. The development app (`mygo dev`) opens links of a
// scheme of its own, for the installed app to keep versebay:// links.
export default ({ command }: { command: string }) => ({
  name: "Versebay",
  identifier: "com.chinnsenn.versebay",
  slug: "versebay",
  version: "0.1.27",
  out: "build",
  urlSchemes: [command === "dev" ? "versebay-dev" : "versebay"],
  macos: {
    icon: "icon/AppIcon.icon",
    minimumSystemVersion: "13.0",
  },
  linux: {
    comment: "A music player for your files and more",
    categories: ["AudioVideo", "Audio", "Player"],
    webview: false,
  },
});
