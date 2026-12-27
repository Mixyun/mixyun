export default function activate(api) {
  return api.sources.registerProvider("youtube-music", (method, input) => {
    switch (method) {
      case "search": return { query: String(input).trim() };
      case "home": return { pages: 0 };
      case "resolve":
        if (!input.id.startsWith("yt:")) throw new Error("Invalid music recording");
        return "yt";
      default: throw new Error("Unsupported music operation");
    }
  });
}