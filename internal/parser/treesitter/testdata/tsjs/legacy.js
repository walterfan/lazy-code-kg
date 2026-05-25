const greet = (name) => "hi " + name;

class Greeter {
  greet(name) {
    return greet(name);
  }
}

module.exports = { greet, Greeter };
