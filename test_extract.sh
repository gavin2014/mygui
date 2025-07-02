#!/bin/bash

# SQL文件提取脚本测试工具

echo "=== SQL提取脚本测试工具 ==="

# 创建测试目录
mkdir -p test_archives
mkdir -p temp_sql

# 创建示例SQL文件
echo "创建示例SQL文件..."

cat > temp_sql/users.sql << 'EOF'
-- 用户表
CREATE TABLE users (
    id INT PRIMARY KEY,
    username VARCHAR(50),
    email VARCHAR(100),
    created_at TIMESTAMP
);

INSERT INTO users VALUES (1, 'alice', 'alice@example.com', NOW());
INSERT INTO users VALUES (2, 'bob', 'bob@example.com', NOW());
EOF

cat > temp_sql/orders.sql << 'EOF'
-- 订单表
CREATE TABLE orders (
    id INT PRIMARY KEY,
    user_id INT,
    total DECIMAL(10,2),
    status VARCHAR(20),
    created_at TIMESTAMP
);

INSERT INTO orders VALUES (1, 1, 99.99, 'completed', NOW());
INSERT INTO orders VALUES (2, 2, 149.50, 'pending', NOW());
EOF

cat > temp_sql/products.sql << 'EOF'
-- 产品表
CREATE TABLE products (
    id INT PRIMARY KEY,
    name VARCHAR(100),
    price DECIMAL(10,2),
    category VARCHAR(50)
);

INSERT INTO products VALUES (1, 'Laptop', 999.99, 'electronics');
INSERT INTO products VALUES (2, 'Mouse', 29.99, 'electronics');
EOF

# 创建ZIP压缩文件
echo "创建ZIP压缩文件..."
cd temp_sql
zip ../test_archives/database_backup.zip *.sql
cd ..

# 创建GZIP压缩文件
echo "创建GZIP压缩文件..."
gzip -c temp_sql/users.sql > test_archives/users_backup.sql.gz
gzip -c temp_sql/orders.sql > test_archives/orders_backup.sql.gz

# 创建一些非SQL文件（应该被忽略）
echo "创建非SQL文件..."
echo "This is a text file" > temp_sql/readme.txt
echo "#!/bin/bash\necho 'hello'" > temp_sql/script.sh
zip test_archives/mixed_files.zip temp_sql/readme.txt temp_sql/script.sh temp_sql/products.sql

# 清理临时目录
rm -rf temp_sql

echo ""
echo "=== 测试文件创建完成 ==="
ls -la test_archives/
echo ""

echo "现在可以运行以下命令测试SQL提取功能："
echo ""
echo "1. 编译提取脚本："
echo "   go build -o extract_sql extract_sql.go"
echo ""
echo "2. 测试提取功能："
echo "   ./extract_sql test_archives/"
echo ""
echo "3. 检查结果："
echo "   ls -la sqls/"
echo "   cat extraction.log"
echo ""
echo "4. 清理测试文件："
echo "   rm -rf test_archives/ sqls/ extraction.log .processed_files.cache" 