#!/bin/bash
# Script para generar documentación y estadísticas del proyecto

echo "📊 CopyRowDeep - Project Statistics"
echo "===================================="
echo ""

# Líneas de código
echo "📝 Lines of Code:"
echo "  Go code:"
find . -name "*.go" -not -path "./vendor/*" | xargs wc -l | tail -1 | awk '{print "    " $1 " lines"}'

echo "  Documentation:"
find . -name "*.md" | xargs wc -l | tail -1 | awk '{print "    " $1 " lines"}'

echo ""

# Archivos
echo "📁 Files:"
echo "  Go files: $(find . -name "*.go" | wc -l)"
echo "  Packages: $(find ./internal -type d | wc -l)"
echo "  Commands: $(find ./cmd -name "*.go" | wc -l)"

echo ""

# Dependencias
echo "📦 Dependencies:"
go list -m all 2>/dev/null | grep -v "github.com/jamaceat/copyrowdeep" | wc -l | awk '{print "  " $1 " external modules"}'

echo ""

# Binario
if [ -f "./copyrowdeep" ]; then
    SIZE=$(du -h ./copyrowdeep | cut -f1)
    echo "💾 Binary size: $SIZE"
fi

echo ""
echo "✅ Project ready!"
