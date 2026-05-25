#pragma once

#include <string>

namespace net {

class Server : public Base {
public:
  Server(const std::string& addr);
  void start();
  void stop();

private:
  std::string addr_;
};

}  // namespace net
