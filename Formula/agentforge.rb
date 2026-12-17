class Agentforge < Formula
  desc "Guardrail-first toolkit for AI-assisted software projects"
  homepage "https://github.com/dhileepdev/agentforge"
  version "0.5.2"

  on_macos do
    on_arm do
      url "https://github.com/dhileepdev/agentforge/releases/download/v#{version}/agentforge_#{version}_darwin_arm64.tar.gz"
      sha256 "7dcef0b7e20cb0aa03f93e679bfe1de2bda59350c9af8ba1d16a0b202dfeb35b"
    end
    on_intel do
      url "https://github.com/dhileepdev/agentforge/releases/download/v#{version}/agentforge_#{version}_darwin_amd64.tar.gz"
      sha256 "85b726d9b871581093e89bba3107667b6a59e1ce5ba128d391ce77e411d5f263"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/dhileepdev/agentforge/releases/download/v#{version}/agentforge_#{version}_linux_arm64.tar.gz"
      sha256 "95dec34a6f6c0cf751d6fd9eedd4f42c1ddb499c69d098287f03bd40aaeb973d"
    end
    on_intel do
      url "https://github.com/dhileepdev/agentforge/releases/download/v#{version}/agentforge_#{version}_linux_amd64.tar.gz"
      sha256 "ae8bbbc8ff11afde04983c2314a9ba0821315ab913203369b169c3f119a84505"
    end
  end

  def install
    bin.install "agentforge"
    (share/"agentforge").install "AGENTS.md", "adapters", "internal", "prompts", "scripts", "skills", "standards", "templates"
  end

  test do
    assert_equal version.to_s, shell_output("#{bin}/agentforge version").strip
    assert_predicate share/"agentforge/scripts/bootstrap.sh", :exist?
  end
end
