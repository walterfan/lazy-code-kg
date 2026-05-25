#include "server.h"
#include <iostream>

namespace net {

Server::Server(const std::string& addr) : addr_(addr) {}

void Server::start() {
  std::cout << "starting " << addr_ << std::endl;
}

void Server::stop() {}

}  // namespace net

int run() { return 0; }
