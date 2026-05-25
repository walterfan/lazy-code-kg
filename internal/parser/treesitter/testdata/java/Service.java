package com.example.svc;

import java.util.List;
import com.example.api.Endpoint;

public class Service extends BaseService implements Endpoint, Runnable {
    private final String name;

    public Service(String name) {
        this.name = name;
    }

    public void start() {
        System.out.println(name);
    }

    public List<String> list() {
        return null;
    }

    public static class Inner {
        public int value;
    }
}
