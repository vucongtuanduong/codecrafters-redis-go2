# 1. Khai báo biến
BINARY_NAME=myapp
BUILD_DIR=bin

# 2. Khai báo các lệnh giả lập
.PHONY: all build run

# 3. Lệnh 'all' phụ thuộc vào 'build' và 'run'
# Khi bạn gõ 'make all' hoặc chỉ gõ 'make', nó sẽ ép lệnh 'build' chạy trước, rồi mới tới lệnh 'run'
all: build run

# 4. Chi tiết lệnh build
build:
	@echo "Compiling..."
	@go build -o $(BUILD_DIR)/$(BINARY_NAME) ./app

# 5. Chi tiết lệnh run
run:
	@./$(BUILD_DIR)/$(BINARY_NAME)
