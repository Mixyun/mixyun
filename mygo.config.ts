import { defineConfig } from "mygo-cli";
import pkg from "./package.json" with { type: "json" };

export default defineConfig({
  name: "MixYun",
  // The slug names the update archives, the Windows installer and the disk
  // image, which release.yml and .github/scripts/package.sh look for by
  // name.
  slug: "mixyun",
  identifier: "app.mixyun.desktop",
  version: pkg.version,
  copyright: "© 2026 MixYun and MixMusic contributors",
  // The icon that `mygo build` makes each platform's icons of. It isn't
  // in resources/, MyGo's place for it by default: `mygo build` ships every
  // file there beside the app, which reads none as it runs (#303).
  icon: "brand/icon.png",
  main: "./cmd/mixyun",
  // MyGo draws the windows in Go and embeds public/ for the Spotify
  // device and music video webviews. Both call Go without generated bindings.
  frontendDist: "public",
  bindings: ".mygo/bindings.ts",
  i18n: { dir: "locales", source: "en" },
  out: "build",
  urlSchemes: ["mixyun"],
  // Apps update themselves from the releases of the repository, signed with
  // the key whose public half is here (the secret one is the
  // MYGO_UPDATER_PRIVATE_KEY secret of the release workflow).
  updates: {
    publicKey: "/RvgrC9+wFaQcdvUYTn2t8tvqG1By3RljBbJWIItThc=",
    github: "Mixyun/mixyun",
  },
  // The release workflow signs with the certificate of its secrets, which
  // it puts in a keychain of its own: `mygo build` signs the app with the
  // hardened runtime and a timestamp, and, with a Developer ID and the App
  // Store Connect key, has Apple notarize the disk image and staples the
  // ticket to both. A certificate of our own, self-signed, only signs.
  // MixYun needs no entitlements: it isn't sandboxed, uses no microphone
  // or camera, sends no Apple events and loads only the system's
  // frameworks; its plugins run in sobek, which makes no machine code, and
  // its web pages in WebKit's own processes. Without the secrets, as on a
  // contributor's Mac, the app is signed ad hoc.
  macos: {
    signingIdentity: process.env.MACOS_SIGNING_IDENTITY || undefined,
    notarize: process.env.NOTARY_KEYCHAIN
      ? { keychainProfile: "mixyun-notary", keychain: process.env.NOTARY_KEYCHAIN }
      : undefined,
    // macOS asks the user before MixYun finds cast devices, or MixYun
    // on other computers (remote control), on the network, and plays on
    // them or controls them, with this reason.
    infoPlist: {
      NSLocalNetworkUsageDescription: "MixYun finds the cast devices on your network, such as Chromecasts and Nest speakers, to play on them, and MixYun on your other computers, to control it.",
      // And before the visualizer first hears Spotify in MixYun, which
      // WebKit's own process plays: through a tap of that process, which
      // macOS counts as recording what other apps play.
      NSAudioCaptureUsageDescription: "MixYun hears the Spotify tracks it plays, for its visualizer and the plugins' analyser. It never records or sends them.",
      NSBonjourServices: ["_googlecast._tcp", "_mixyun._tcp"],
    },
  },
  // The workflow's code signing certificate, whose password is
  // MYGO_WINDOWS_CERTIFICATE_PASSWORD: osslsigncode signs the app, the
  // installer and its uninstaller with it, timestamped. Unsigned without it.
  windows: {
    certificate: process.env.WINDOWS_CERTIFICATE_FILE || undefined,
  },
  linux: {
    comment: "YouTube Music and Spotify in one customizable player",
    categories: ["AudioVideo", "Audio", "Player"],
    command: "mixyun",
    // MixYun plays through PulseAudio, which PipeWire serves too, or
    // ALSA, and keeps sign-ins in the keyring with libsecret. MyGo draws
    // with GTK 4 and shows Google's sign-in to YouTube Music in
    // WebKitGTK 6.0, which it declares. The tray icon serves
    // StatusNotifierItem over D-Bus and needs no library.
    depends: ["libpulse0 | libasound2 | libasound2t64", "libsecret-1-0"],
  },
  // iPhone and iPad (docs/architecture/phones.md). Each key that phones'
  // tasks need is here from the start, so that those changes keep out of
  // this file.
  ios: {
    // Music goes on with the screen locked and in other apps.
    backgroundModes: ["audio"],
    // Both ways on iPhones, MyGo's default: iOS never turns to one left out
    // here, and the lyrics stage turns on its side (#916) where phones
    // otherwise stay upright (#895, with mygo.SetOrientations). iPads turn
    // every way.
    orientations: ["portrait", "landscape"],
    // The same mark and background as the Android launch screen.
    launchScreen: { background: "#10284D", image: "brand/launch.png" },
    infoPlist: {
      // MixYun on a phone controls MixYun on a computer, which it finds
      // on the network: iOS asks first, with this reason. It hides the
      // services NSBonjourServices doesn't name, as macOS does.
      NSLocalNetworkUsageDescription: "MixYun finds MixYun on your computers on the network, to control it.",
      NSBonjourServices: ["_googlecast._tcp", "_mixyun._tcp", "_fcast._tcp"],
      // The pages of web views reach those over plain HTTP.
      NSAppTransportSecurity: { NSAllowsLocalNetworking: true },
      // MixYun's folder in the Files app, where the songs it plays from
      // the phone go, opened in place.
      UIFileSharingEnabled: true,
      LSSupportsOpeningDocumentsInPlace: true,
    },
  },
  // Android phones and tablets. MyGo declares INTERNET, the network's
  // state and notifications (POST_NOTIFICATIONS) itself.
  android: {
    // The package Android knows MixYun by: an APK installs over one of
    // the same package and key alone. Not the old MixMusic app.mixmusic,
    // so that both install side by side, and never as an update of the
    // other.
    identifier: "app.mixyun",
    // MyGo assigns 10000 to 1.0.0 including its betas. Reserve 10000 for stable.
    versionCode: pkg.version.startsWith("1.0.0-beta.")
      ? 9000 + Number(pkg.version.slice("1.0.0-beta.".length))
      : undefined,
    // The launcher masks the mark generated by tools/phoneicons.
    adaptiveIcon: { foreground: "brand/android-foreground.png", background: "#10284D" },
    splash: "#10284D",
    // The release workflow signs the APK with MixYun's upload key, the
    // keystore of its ANDROID_KEYSTORE secret, whose passwords are
    // MYGO_ANDROID_KEYSTORE_PASSWORD and MYGO_ANDROID_KEY_PASSWORD
    // (CONTRIBUTING.md). Each release must: Android installs an update
    // signed otherwise only after the user uninstalls the app. Without
    // it, as in CI and on a contributor's computer, the debug key signs.
    keystore: process.env.ANDROID_KEYSTORE_FILE || undefined,
    keyAlias: "upload",
    // The release's APK of every chip stores its native libraries
    // compressed (#1078): it holds three chips' libraries, about 70 MB
    // each, so it's a third of the size to download, and the installer
    // extracts its own chip's alone. Each chip's APK keeps its library
    // uncompressed, which Android loads straight from the APK.
    extractNativeLibs: process.env.MIXYUN_ANDROID_COMPRESSED_LIBS === "1",
    permissions: [
      // Music goes on in the background, in a media playback service.
      "FOREGROUND_SERVICE",
      "FOREGROUND_SERVICE_MEDIA_PLAYBACK",
      "WAKE_LOCK",
      // The songs on the phone (#902): READ_MEDIA_AUDIO from Android 13,
      // READ_EXTERNAL_STORAGE on 8 to 12, which later ones ignore.
      "READ_MEDIA_AUDIO",
      "READ_EXTERNAL_STORAGE",
      // Finding MixYun on computers, and speakers, with multicast DNS.
      "CHANGE_WIFI_MULTICAST_STATE",
    ],
  },
});
