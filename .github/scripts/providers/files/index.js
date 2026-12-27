export default function activate(api) {
  return api.sources.registerProvider("files", (method, input) => {
    switch (method) {
      case "search": {
        const terms = input.query.trim().split(/\s+/).filter(Boolean);
        return { query: terms.join(" "), limit: Math.min(input.limit, 100), kinds: ["tracks", "albums", "artists"] };
      }
      case "resolve":
        if (!input.id.startsWith("file:") || input.id.length <= 5) throw new Error("Invalid local track");
        return "file";
      case "browse":
        return { views: ["songs", "albums", "artists"], extensions: [".flac", ".mp3", ".m4a", ".mp4", ".ogg", ".oga", ".opus", ".wav", ".wave"] };
      default: throw new Error("Unsupported file operation");
    }
  });
}