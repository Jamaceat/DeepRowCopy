#!/bin/bash
# Script de ejemplo para usar CopyRowDeep

set -e

# Colores para output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

echo -e "${GREEN}🚀 CopyRowDeep - Script de Ejemplo${NC}"
echo ""

# Verificar si existe el binario
if [ ! -f "./copyrowdeep" ]; then
    echo -e "${YELLOW}⚠️  Binario no encontrado. Compilando...${NC}"
    make build || go build -o copyrowdeep main.go
    echo -e "${GREEN}✅ Compilación exitosa${NC}"
fi

# Verificar si existe config.yml
if [ ! -f "./config.yml" ]; then
    echo -e "${YELLOW}⚠️  config.yml no encontrado. Copiando ejemplo...${NC}"
    cp config.example.yml config.yml
    echo -e "${RED}❌ Por favor edita config.yml con tus datos de conexión${NC}"
    exit 1
fi

echo -e "${GREEN}📋 Configuración encontrada${NC}"
echo ""

# Mostrar ayuda
echo -e "${YELLOW}=== Opciones disponibles ===${NC}"
echo "1) copy           - Extraer fila y dependencias"
echo "2) version        - Ver versión"
echo "3) test-config    - Probar conexión a BD"
echo "4) exit           - Salir"
echo ""

read -p "Selecciona una opción [1-4]: " option

case $option in
    1)
        echo -e "${GREEN}🔄 Iniciando extracción...${NC}"
        ./copyrowdeep copy
        if [ $? -eq 0 ]; then
            echo ""
            echo -e "${GREEN}✅ Extracción completada${NC}"
            if [ -f "output.sql" ]; then
                echo -e "${YELLOW}📄 Archivo generado: output.sql ($(wc -l < output.sql) líneas)${NC}"
                echo ""
                echo "Para aplicar en otra base de datos:"
                echo "  psql -h <host> -U <user> -d <database> -f output.sql"
            fi
        else
            echo -e "${RED}❌ Error en la extracción${NC}"
        fi
        ;;
    2)
        ./copyrowdeep version
        ;;
    3)
        echo -e "${GREEN}🔌 Probando conexión...${NC}"
        # Extraer datos de config.yml y probar conexión
        HOST=$(grep "host:" config.yml | awk '{print $2}')
        PORT=$(grep "port:" config.yml | awk '{print $2}')
        USER=$(grep "user:" config.yml | head -1 | awk '{print $2}')
        DB=$(grep "database:" config.yml | tail -1 | awk '{print $2}')
        
        echo "Intentando conectar a: $USER@$HOST:$PORT/$DB"
        
        # Nota: esto requiere psql instalado
        if command -v psql &> /dev/null; then
            psql -h "$HOST" -p "$PORT" -U "$USER" -d "$DB" -c "SELECT version();" 2>&1 | head -5
        else
            echo -e "${YELLOW}⚠️  psql no encontrado. Instalalo para probar la conexión${NC}"
        fi
        ;;
    4)
        echo "Saliendo..."
        exit 0
        ;;
    *)
        echo -e "${RED}❌ Opción inválida${NC}"
        exit 1
        ;;
esac
