// disklessd 无盘服务骨架（C++）。
// 当前实现：启动前反向调用portal portald 校验机位授权，未授权则拒绝挂载镜像。
// 正式版需要补齐：PXE/iPXE 引导、iSCSI Target、母盘镜像与差分回写、Windows 虚拟磁盘驱动。

#include <cstring>
#include <iostream>
#include <string>

#ifdef _WIN32
#include <winsock2.h>
#include <ws2tcpip.h>
#pragma comment(lib, "ws2_32.lib")
#else
#include <arpa/inet.h>
#include <netdb.h>
#include <sys/socket.h>
#include <unistd.h>
#endif

namespace {

std::string parseHost(const std::string& url, std::string& port) {
    std::string rest = url;
    auto scheme = rest.find("://");
    if (scheme != std::string::npos) rest = rest.substr(scheme + 3);
    auto colon = rest.find(':');
    if (colon == std::string::npos) {
        port = "80";
        return rest;
    }
    port = rest.substr(colon + 1);
    return rest.substr(0, colon);
}

bool contains(const std::string& haystack, const std::string& needle) {
    return haystack.find(needle) != std::string::npos;
}

// 向 portald 发起授权校验，返回 HTTP 响应体中包含 "authorized":true 时为通过。
bool checkAuthorization(const std::string& host, const std::string& port,
                        const std::string& machineId) {
#ifdef _WIN32
    WSADATA wsa{};
    if (WSAStartup(MAKEWORD(2, 2), &wsa) != 0) return false;
#endif

    addrinfo hints{};
    hints.ai_family = AF_INET;
    hints.ai_socktype = SOCK_STREAM;
    addrinfo* result = nullptr;
    if (getaddrinfo(host.c_str(), port.c_str(), &hints, &result) != 0) {
#ifdef _WIN32
        WSACleanup();
#endif
        return false;
    }

    int fd = ::socket(result->ai_family, result->ai_socktype, result->ai_protocol);
    if (fd < 0 || ::connect(fd, result->ai_addr, (int)result->ai_addrlen) != 0) {
        freeaddrinfo(result);
#ifdef _WIN32
        WSACleanup();
#endif
        return false;
    }
    freeaddrinfo(result);

    const std::string request =
        "POST /api/diskless/auth?machine_id=" + machineId + " HTTP/1.1\r\n"
        "Host: " + host + ":" + port + "\r\n"
        "Content-Length: 0\r\n"
        "Connection: close\r\n\r\n";
    ::send(fd, request.data(), (int)request.size(), 0);

    std::string response;
    char buffer[4096];
    while (true) {
#ifdef _WIN32
        int n = ::recv(fd, buffer, sizeof(buffer), 0);
#else
        ssize_t n = ::recv(fd, buffer, sizeof(buffer), 0);
#endif
        if (n <= 0) break;
        response.append(buffer, (size_t)n);
    }

#ifdef _WIN32
    ::closesocket(fd);
    WSACleanup();
#else
    ::close(fd);
#endif
    return contains(response, "\"authorized\":true");
}

}  // namespace

int main(int argc, char* argv[]) {
    const std::string machineId = argc > 1 ? argv[1] : "A01";
    const std::string portalUrl = argc > 2 ? argv[2] : "http://127.0.0.1:19001";

    std::string port;
    const std::string host = parseHost(portalUrl, port);

    std::cout << "disklessd: 校验机位 " << machineId << " 授权 (" << host << ":" << port << ")\n";
    if (!checkAuthorization(host, port, machineId)) {
        std::cerr << "disklessd: 授权失败或portal不可达，拒绝挂载镜像\n";
        return 1;
    }

    std::cout << "disklessd: 授权通过，允许挂载镜像\n";
    // TODO: 接入 PXE/iSCSI、母盘与差分回写、虚拟磁盘驱动（需 WDK + EV 签名）。
    return 0;
}
