# Build tasks for the einvoice command line tool.

require 'digest'
require 'fileutils'

# Get version from git tag (e.g., "v1.0.0" or "v1.0.0-3-g1a2b3c4")
def git_version
  version = `git describe --tags --always --match 'v*' 2>/dev/null`.strip
  version.empty? ? "dev" : version.sub(/^v/, "")
end

@einvoice_version = git_version

PLATFORMS = [
  { os: "linux",   arch: "amd64", ext: "",     name: "linux" },
  { os: "linux",   arch: "arm64", ext: "",     name: "linux" },
  { os: "darwin",  arch: "amd64", ext: "",     name: "macos" },
  { os: "darwin",  arch: "arm64", ext: "",     name: "macos" },
  { os: "windows", arch: "amd64", ext: ".exe", name: "windows" },
]

DIST_DIR = "dist"

desc "Show rake description"
task :default do
  puts
  puts "Run 'rake -T' for a list of tasks."
  puts
  puts "Use 'rake build' to build the 'einvoice' command line tool."
  puts
end

desc "Build the 'einvoice' binary"
task :build do
  sh "go build -trimpath -ldflags '-s -w -X main.Version=#{@einvoice_version}' -o bin/einvoice ./cmd/einvoice"
end

desc "Show version information"
task :showversion do
  puts "einvoice version #{@einvoice_version}"
end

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

  sums = dist_archives.sort.map { |a| "#{Digest::SHA256.file(a).hexdigest}  #{File.basename(a)}\n" }
  File.write("#{DIST_DIR}/SHA256SUMS", sums.join)
end

desc "Clean distribution artifacts"
task :distclean do
  FileUtils.rm_rf(DIST_DIR)
end

def dist_archives
  Dir["#{DIST_DIR}/*.tar.gz"] + Dir["#{DIST_DIR}/*.zip"]
end
