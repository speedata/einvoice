# Distribution tasks for the einvoice command line tool:
# cross-compilation, code signing and notarization of the macOS binaries,
# and the GitHub release.

require 'digest'
require 'fileutils'

PLATFORMS = [
  { os: "linux",   arch: "amd64", ext: "",     name: "linux" },
  { os: "linux",   arch: "arm64", ext: "",     name: "linux" },
  { os: "darwin",  arch: "amd64", ext: "",     name: "macos" },
  { os: "darwin",  arch: "arm64", ext: "",     name: "macos" },
  { os: "windows", arch: "amd64", ext: ".exe", name: "windows" },
]

# macOS signing identity (from: security find-identity -v -p codesigning)
SIGNING_IDENTITY = ENV.fetch("SIGNING_IDENTITY",
  "Developer ID Application: PATRICK GUENTER GUNDLACH (3Y98DLKYBJ)")

# Notarization keychain profile
# (created with: xcrun notarytool store-credentials "notary")
NOTARY_PROFILE = ENV.fetch("NOTARY_PROFILE", "notary")

DIST_DIR = "dist"
CHANGELOG = "CHANGELOG.md"

desc "Build binaries for all platforms"
task :crossbuild do
  FileUtils.mkdir_p(DIST_DIR)
  ldflags = "-s -w -X main.Version=#{@einvoice_version}"

  PLATFORMS.each do |p|
    output = "#{DIST_DIR}/einvoice-#{p[:name]}-#{p[:arch]}#{p[:ext]}"
    puts "Building #{output}..."
    sh "CGO_ENABLED=0 GOOS=#{p[:os]} GOARCH=#{p[:arch]} go build -trimpath -ldflags '#{ldflags}' -o #{output} ./cmd/einvoice"
  end
end

desc "Sign macOS binaries"
task :sign => :crossbuild do
  darwin_binaries.each do |bin|
    puts "Signing #{bin}..."
    sh %Q{codesign --force --options runtime --sign "#{SIGNING_IDENTITY}" --timestamp "#{bin}"}
    sh %Q{codesign --verify --verbose "#{bin}"}
  end
end

desc "Notarize macOS binaries"
task :notarize => :sign do
  darwin_binaries.each do |bin|
    zipfile = "#{bin}.zip"
    puts "Notarizing #{bin}..."
    sh %Q{zip -j "#{zipfile}" "#{bin}"}
    # Plain binaries cannot be stapled; Gatekeeper checks the
    # notarization online on first launch.
    sh %Q{xcrun notarytool submit "#{zipfile}" --keychain-profile "#{NOTARY_PROFILE}" --wait}
    FileUtils.rm(zipfile)
  end
  puts "Notarization complete!"
end

desc "Create distribution archives and checksums"
task :archives => :crossbuild do
  extras = %w[Readme.md License.md CHANGELOG.md].select { |f| File.exist?(f) }

  PLATFORMS.each do |p|
    binary = "#{DIST_DIR}/einvoice-#{p[:name]}-#{p[:arch]}#{p[:ext]}"
    basename = "einvoice-#{p[:name]}-#{p[:arch]}"
    archive_dir = "#{DIST_DIR}/archive-tmp/#{basename}"

    FileUtils.rm_rf(archive_dir)
    FileUtils.mkdir_p(archive_dir)
    FileUtils.cp(binary, "#{archive_dir}/einvoice#{p[:ext]}")
    extras.each { |f| FileUtils.cp(f, archive_dir) }

    if p[:os] == "windows"
      sh %Q{cd "#{DIST_DIR}/archive-tmp" && zip -qr "../#{basename}.zip" "#{basename}"}
    else
      sh %Q{tar -czf "#{DIST_DIR}/#{basename}.tar.gz" -C "#{DIST_DIR}/archive-tmp" "#{basename}"}
    end
  end
  FileUtils.rm_rf("#{DIST_DIR}/archive-tmp")

  sums = archives.sort.map { |a| "#{Digest::SHA256.file(a).hexdigest}  #{File.basename(a)}\n" }
  File.write("#{DIST_DIR}/SHA256SUMS", sums.join)
end

desc "Build, sign and notarize all binaries and create the archives (macOS only)"
task :dist do
  abort "rake dist signs the macOS binaries and must run on macOS." unless RUBY_PLATFORM =~ /darwin/

  FileUtils.rm_rf(DIST_DIR)
  %i[crossbuild sign notarize archives].each do |t|
    Rake::Task[t].reenable
    Rake::Task[t].invoke
  end
end

desc "Tag the release and publish it on GitHub with signed binaries"
task :release do
  abort "rake release signs the macOS binaries and must run on macOS." unless RUBY_PLATFORM =~ /darwin/

  unless system("git diff --quiet && git diff --cached --quiet")
    abort "Working directory is not clean. Commit or stash your changes first."
  end

  # Releases are made from main as merged on GitHub.
  branch = `git rev-parse --abbrev-ref HEAD`.strip
  abort "Releases are made from main, not from #{branch}." unless branch == "main"
  sh "git fetch --quiet origin main"
  unless `git rev-parse HEAD`.strip == `git rev-parse origin/main`.strip
    abort "main differs from origin/main. Pull (or merge the release PR) first."
  end

  existing_tag = `git tag --points-at HEAD --list 'v*'`.strip.split("\n").first
  if existing_tag
    tag = existing_tag
    puts "Using existing tag: #{tag}"
  else
    suggested = suggest_next_version
    print "Release tag [#{suggested}]: "
    input = STDIN.gets.to_s.strip
    tag = input.empty? ? suggested : input
  end
  abort "Tag #{tag} is not of the form vX.Y.Z[-pre]." unless tag =~ /\Av\d+\.\d+\.\d+(-[0-9A-Za-z.]+)?\z/

  version = tag.sub(/^v/, "")
  notes = changelog_section(version)
  abort "#{CHANGELOG} has no section for #{version}. Prepare the changelog first." unless notes

  # Build, sign and notarize before the tag is published, so that a
  # failing notarization leaves nothing behind on GitHub.
  @einvoice_version = version
  Rake::Task[:dist].invoke

  unless existing_tag
    sh "git tag -a #{tag} -m 'Release #{tag}'"
  end
  sh "git push origin #{tag}"

  notes_file = "#{DIST_DIR}/release-notes.md"
  File.write(notes_file, notes + "\n\nSee [#{CHANGELOG}](https://github.com/speedata/einvoice/blob/#{tag}/#{CHANGELOG}) for all releases.\n")

  assets = archives + ["#{DIST_DIR}/SHA256SUMS"]
  prerelease = tag.include?("-") ? "--prerelease" : ""
  puts "Creating release #{tag} with: #{assets.join(', ')}"
  sh %Q{gh release create "#{tag}" #{assets.join(' ')} --verify-tag --title "#{tag}" --notes-file "#{notes_file}" #{prerelease}}
end

desc "Show the release notes for a version from #{CHANGELOG}"
task :release_notes, [:version] do |t, args|
  version = (args[:version] || @einvoice_version).to_s.sub(/^v/, "")
  notes = changelog_section(version)
  abort "#{CHANGELOG} has no section for #{version}." unless notes
  puts notes
end

desc "Clean distribution artifacts"
task :distclean do
  FileUtils.rm_rf(DIST_DIR)
end

def darwin_binaries
  Dir["#{DIST_DIR}/einvoice-macos-*"].reject { |f| f.end_with?(".zip", ".tar.gz") }
end

def archives
  Dir["#{DIST_DIR}/*.tar.gz"] + Dir["#{DIST_DIR}/*.zip"]
end

# changelog_section returns the body of the "## [version] - date" section
# of the changelog, or nil if there is none. It warns if the date is not
# today.
def changelog_section(version)
  lines = File.readlines(CHANGELOG, chomp: true)
  start = lines.index { |l| l.start_with?("## [#{version}]") }
  return nil unless start

  if lines[start] =~ /\d{4}-\d{2}-\d{2}/ && $& != Time.now.strftime("%Y-%m-%d")
    warn "Warning: #{CHANGELOG} dates #{version} #{$&}, today is #{Time.now.strftime('%Y-%m-%d')}."
  end

  stop = lines[(start + 1)..].index { |l| l.start_with?("## [") || l =~ /^\[[^\]]+\]: / }
  body = stop ? lines[(start + 1)..(start + stop)] : lines[(start + 1)..]
  body.join("\n").strip
end

# suggest_next_version proposes the newest changelog version that has no
# tag yet, or the next patch version.
def suggest_next_version
  File.readlines(CHANGELOG).each do |l|
    next unless l =~ /^## \[(\d+\.\d+\.\d+[^\]]*)\]/
    tag = "v#{$1}"
    return tag if `git tag --list #{tag}`.strip.empty?
    break
  end

  last = `git describe --tags --abbrev=0 --match 'v*' 2>/dev/null`.strip
  return "v0.1.0" if last.empty?
  last =~ /^v?(\d+)\.(\d+)\.(\d+)$/ ? "v#{$1}.#{$2}.#{$3.to_i + 1}" : last
end
