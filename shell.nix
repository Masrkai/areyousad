{ pkgs ? import <nixpkgs> {} }:

pkgs.mkShell {
  buildInputs = with pkgs; [
    go
    gopls
    turso
    libnotify
  ];

  shellHook = ''
    echo "areyousad development shell"
    echo "Go version: $(go version)"
    echo ""
    echo "Available commands:"
    echo "  go build ./cmd/areyousad  - Build the binary"
    echo "  go test ./...             - Run all tests"
    echo "  ./areyousad -config ...   - Run the application"
  '';
}