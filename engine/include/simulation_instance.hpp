#ifndef SIMULATION_INSTANCE_HPP
#define SIMULATION_INSTANCE_HPP

#include <vector>
#include <mutex>
#include <atomic>
#include <cmath>
#include <algorithm>
#include <iostream>
#include "body.hpp"
#include "simulation.grpc.pb.h"
#include "quadtree.hpp"

// Structure to hold derivatives: change in position (dx, dy) and change in velocity (dvx, dvy)
struct Derivative {
    double dx, dy;
    double dvx, dvy;
};

class SimulationInstance {
private:
    std::mutex m_mutex;
    std::vector<Body> m_bodies;
    
    bool m_scene_loaded = false;
    bool m_is_running = false;
    std::atomic<double> m_speed_multiplier{1.0};

    double m_current_time = 0.0;
    double m_frame = 0.0;
    double m_step_accumulator = 0.0;
    const int MAX_SUBSTEPS = 100;

    bool m_galaxy_mode = false;
    const double CENTRAL_MASS = 1.0e14;
    const double SWALLOW_RADIUS = 30.0;
    const double SPAWN_RADIUS = 10000.0;

    bool m_quadtree_mode = false;

    // Helper to build a quadtree for a given set of bodies
    QuadTreeNode build_quadtree(const std::vector<Body>& bodies) {
        // Find bounding box encompassing all active bodies
        double min_x = 1e9, max_x = -1e9;
        double min_y = 1e9, max_y = -1e9;

        for (const auto& body : bodies) {
            if (!body.alive) continue;
            min_x = std::min(min_x, body.state.x);
            max_x = std::max(max_x, body.state.x);
            min_y = std::min(min_y, body.state.y);
            max_y = std::max(max_y, body.state.y);
        }

        // Compute center dimensions with a safety margin (padding)
        double center_x = (min_x + max_x) / 2.0;
        double center_y = (min_y + max_y) / 2.0;
        double max_span = std::max(max_x - min_x, max_y - min_y);
        double root_width = std::max(max_span * 2.0, 1000.0);

        // Build the QuadTree from scratch for this frame
        QuadTreeNode root(center_x, center_y, root_width, root_width);
        for (const auto& body : bodies) {
            if (body.alive) {
                // pass a non-const pointer to the body
                root.insert(const_cast<Body*>(&body));
            }
        }
        return root;
    }

    std::vector<Derivative> compute_derivatives(const std::vector<Body>& bodies, const QuadTreeNode& root) {
        int n = bodies.size();
        std::vector<Derivative> derivs(n);
        for (int i = 0; i < n; ++i) {
            if (!bodies[i].alive) {
                derivs[i] = Derivative{0.0, 0.0, 0.0, 0.0};
                continue;
            }
            double ax = 0.0, ay = 0.0;
            root.calculateForce(bodies[i], ax, ay, 0.5);
            derivs[i] = Derivative{bodies[i].state.vx, bodies[i].state.vy, ax, ay};
        }
        return derivs;
    }

    void initialize_galaxy_scene() {
        std::cout << "[DEBUG C++] initialize_galaxy_scene() CALLED. Clearing old bodies..." << std::endl;
        m_bodies.clear();

        // Create the Central Black hole anchor
        Body anchor(-9999, CENTRAL_MASS, 0.0, 0.0, 0.0, 0.0, Body::radiusFromMass(CENTRAL_MASS), true);
        m_bodies.insert(m_bodies.begin(), anchor);

        // Generate an initial disk of orbiting particles (e.g., 150 bodies)
        int num_particles = 100;
        for (int i = 0; i < num_particles; ++i) {
            // Distribute particles between SWALLOW_RADIUS and SPAWN_RADIUS
            double r = SWALLOW_RADIUS + (static_cast<double>(rand()) / RAND_MAX) * (SPAWN_RADIUS - SWALLOW_RADIUS);
            double theta = (static_cast<double>(rand()) / RAND_MAX) * 2.0 * M_PI;

            double x = r * std::cos(theta);
            double y = r * std::sin(theta);

            // Stable circular orbit velocity: v = sqrt(G * M / r)
            double v_orbit = std::sqrt((G * CENTRAL_MASS) / r);

            // Tangential velocity vector components: (-v * sin(theta), v * cos(theta))
            double vx = -v_orbit * std::sin(theta);
            double vy = v_orbit * std::cos(theta);

            // Standard small mass for debris particles
            double particle_mass = 1.0e3; 
            int body_id = i + 1;

            Body debris(body_id, particle_mass, x, y, vx, vy, Body::radiusFromMass(particle_mass), true);
            m_bodies.push_back(debris);
        }

        m_scene_loaded = true;
        m_current_time = 0.0;
        m_frame = 0;
        std::cout << "[DEBUG C++] Galaxy scene initialized successfully. Total bodies: " << m_bodies.size() << std::endl;
    }

    // Handling respawns of swallowed particles during playback
    void process_galaxy_mode() {
        if (!m_galaxy_mode) return;

        for (auto& body : m_bodies) {
            if (body.id == -9999 || !body.alive) continue;
            
            double r2 = body.state.x * body.state.x + body.state.y * body.state.y;
            if (r2 <= SWALLOW_RADIUS * SWALLOW_RADIUS) {
                double theta = static_cast<double>(rand()) / RAND_MAX * 2.0 * M_PI;
                body.state.x = SPAWN_RADIUS * std::cos(theta);
                body.state.y = SPAWN_RADIUS * std::sin(theta);

                double v_orbit = std::sqrt((G * CENTRAL_MASS) / SPAWN_RADIUS);
                body.state.vx = -v_orbit * std::sin(theta);
                body.state.vy = v_orbit * std::cos(theta);
                body.alive = true;
            }
        }
    }

    // Perform a single Runge-Kutta 4th Order step for the entire universe
    void rk4_step(double dt) {
        int n = m_bodies.size();
        if (n == 0) return;

        // Calculate k1 (at current position) for everyone
        QuadTreeNode tree_k1 = build_quadtree(m_bodies);
        std::vector<Derivative> k1 = compute_derivatives(m_bodies, tree_k1);

        // Creating temporary universe shifted halfway using k1
        std::vector<Body> universe_k2 = m_bodies;
        for (int i = 0; i < n; ++i) {
            universe_k2[i].state.x += k1[i].dx * dt * 0.5;
            universe_k2[i].state.y += k1[i].dy * dt * 0.5;
            universe_k2[i].state.vx += k1[i].dvx * dt * 0.5;
            universe_k2[i].state.vy += k1[i].dvy * dt * 0.5;
        }

        // Calculate k2 (with shifted universe) for everyone
        QuadTreeNode tree_k2 = build_quadtree(universe_k2);
        std::vector<Derivative> k2 = compute_derivatives(universe_k2, tree_k2);

        // Creating temporary universe shifted halfway using k2
        std::vector<Body> universe_k3 = m_bodies;
        for (int i = 0; i < n; ++i) {
            universe_k3[i].state.x += k2[i].dx * dt * 0.5;
            universe_k3[i].state.y += k2[i].dy * dt * 0.5;
            universe_k3[i].state.vx += k2[i].dvx * dt * 0.5;
            universe_k3[i].state.vy += k2[i].dvy * dt * 0.5;
        }

        // Calculate k3 (with shifted universe) for everyone
        QuadTreeNode tree_k3 = build_quadtree(universe_k3);
        std::vector<Derivative> k3 = compute_derivatives(universe_k3, tree_k3);

        // Creating temporary universe shifted a full step using k3
        std::vector<Body> universe_k4 = m_bodies;
        for (int i = 0; i < n; ++i) {
            universe_k4[i].state.x += k3[i].dx * dt;
            universe_k4[i].state.y += k3[i].dy * dt;
            universe_k4[i].state.vx += k3[i].dvx * dt;
            universe_k4[i].state.vy += k3[i].dvy * dt;
        }

        // Calculate k4 (with shifted universe) for everyone
        QuadTreeNode tree_k4 = build_quadtree(universe_k4);
        std::vector<Derivative> k4 = compute_derivatives(universe_k4, tree_k4);

        // Updating the real universe states using the weighted average
        for (int i = 0; i < n; ++i) {
            if (!m_bodies[i].alive) {
                m_bodies[i].state.vx = 0.0;
                m_bodies[i].state.vy = 0.0;
                continue;
            }

            m_bodies[i].state.x += (dt / 6.0) * (k1[i].dx + 2.0 * k2[i].dx + 2.0 * k3[i].dx + k4[i].dx);
            m_bodies[i].state.y += (dt / 6.0) * (k1[i].dy + 2.0 * k2[i].dy + 2.0 * k3[i].dy + k4[i].dy);
            m_bodies[i].state.vx += (dt / 6.0) * (k1[i].dvx + 2.0 * k2[i].dvx + 2.0 * k3[i].dvx + k4[i].dvx);
            m_bodies[i].state.vy += (dt / 6.0) * (k1[i].dvy + 2.0 * k2[i].dvy + 2.0 * k3[i].dvy + k4[i].dvy);
        }
    }

    // squared distance helper
    inline double dist2(const State& a, const State& b) {
        double dx = a.x - b.x;
        double dy = a.y - b.y;
        return dx * dx + dy * dy;
    }

    // Absorb & Merge (inelastic coalescence logic)
    void resolve_collisions() {
        const int n = m_bodies.size();
        // pairwise check (O(n^2))
        for (int i = 0; i < n; ++i) {
            if (!m_bodies[i].alive) continue;
            for (int j = i + 1; j < n; ++j) {
                if (!m_bodies[j].alive) continue;

                double rsum = m_bodies[i].radius + m_bodies[j].radius;
                double rsum2 = rsum * rsum;
                double d2 = dist2(m_bodies[i].state, m_bodies[j].state);
                if (d2 <= rsum2) {
                    // choose heavier as absorber
                    Body *a = &m_bodies[i];
                    Body *b = &m_bodies[j];
                    if (b->mass > a->mass) std::swap(a, b);

                    // linear momentum conservation (inelastic merge)
                    double vx_final = (a->mass * a->state.vx + b->mass * b->state.vx) / (a->mass + b->mass);
                    double vy_final = (a->mass * a->state.vy + b->mass * b->state.vy) / (a->mass + b->mass);

                    a->state.vx = vx_final;
                    a->state.vy = vy_final;
                    a->mass = a->mass + b->mass;
                    // Update absorber radius from mass
                    a->radius = Body::radiusFromMass(a->mass);

                    // Mark victim dead (will be skipped when sending telemetry)
                    b->alive = false;
                    std::cerr << "[collision] absorber=" << a->id << " new_mass=" << a->mass << " new_radius=" << a->radius << "\n";
                }
            }
        }
    }

public:
    SimulationInstance() = default;

    // Load or replace bodies from an incoming scene request
    void uploadScene(const astrophysics::UploadSceneRequest& request) {
        std::lock_guard<std::mutex> lock(m_mutex);
        m_bodies.clear();
        for (const auto& body : request.bodies()) {
            Body new_body(
                static_cast<int>(body.id()),
                body.mass(),
                body.x(),
                body.y(),
                body.vx(),
                body.vy()
            );
            if (body.radius() > 0) new_body.radius = body.radius();
            new_body.alive = body.alive();
            m_bodies.push_back(new_body);
        }
        m_scene_loaded = true;
        m_is_running = false;
        m_current_time = 0.0;
        m_frame = 0;
        m_step_accumulator = 0.0;
    }

    // Control playback state (Play / Pause)
    void setRunning(bool running) {
        std::lock_guard<std::mutex> lock(m_mutex);
        m_is_running = running;
    }

    void setGalaxyMode(bool enabled) {
        std::cout << "[DEBUG C++] setGalaxyMode() received value: " << (enabled ? "TRUE" : "FALSE") << std::endl;
        std::lock_guard<std::mutex> lock(m_mutex);
        m_galaxy_mode = enabled;
        if (enabled) {
            initialize_galaxy_scene();
        } else {
            m_bodies.clear();           // clear galaxy items if toggled off
            m_scene_loaded = false;
            m_is_running = false;
            std::cout << "[DEBUG C++] Galaxy mode disabled, bodies cleared." << std::endl;
        }
    }

    void setQuadTreeMode(bool enabled) {
        std::lock_guard<std::mutex> lock(m_mutex);
        m_quadtree_mode = enabled;
    }

    bool isRunning() {
        std::lock_guard<std::mutex> lock(m_mutex);
        return m_is_running;
    }

    bool isSceneLoaded() {
        std::lock_guard<std::mutex> lock(m_mutex);
        return m_scene_loaded;
    }

    bool isGalaxyMode() {
        std::lock_guard<std::mutex> lock(m_mutex);
        return m_galaxy_mode;
    }

    void setSpeedMultiplier(double mult) {
        m_speed_multiplier.store(std::max(0.0, mult), std::memory_order_relaxed);
        std::cout << "⚙️ C++ Engine received speed multiplier: " << m_speed_multiplier.load() << std::endl;
    }

    // Perform a single simulation if tick running
    void tick() {
        std::lock_guard<std::mutex> lock(m_mutex);
        if (!m_scene_loaded || !m_is_running) return;

        m_step_accumulator += m_speed_multiplier.load(std::memory_order_relaxed);
        int steps = static_cast<int>(std::floor(m_step_accumulator));
        if (steps > MAX_SUBSTEPS) steps = MAX_SUBSTEPS;

        double dt = 1.0;
        for (int s = 0; s < steps; ++s) {
            rk4_step(dt);
            resolve_collisions();
            process_galaxy_mode();
            m_current_time += dt;
        }
        m_step_accumulator -= steps;
        m_frame++;
    }

    // Populate a Protobuf TelemetryFrame with current instance state
    void populateTelemetry(astrophysics::TelemetryFrame& frame_msg) {
        std::lock_guard<std::mutex> lock(m_mutex);
        frame_msg.set_frame_number(m_frame);
        frame_msg.set_timestamp(m_current_time);

        frame_msg.clear_bodies();
        frame_msg.clear_quadtree_nodes();

        for (const auto& body : m_bodies) {
            auto* state_msg = frame_msg.add_bodies();
            state_msg->set_id(body.id);
            state_msg->set_mass(body.mass);
            state_msg->set_x(body.state.x);
            state_msg->set_y(body.state.y);
            state_msg->set_vx(body.state.vx);
            state_msg->set_vy(body.state.vy);
            state_msg->set_radius(body.radius);
            state_msg->set_alive(body.alive);
        }

        if (m_scene_loaded && !m_bodies.empty() && m_quadtree_mode) {
            QuadTreeNode root_tree = build_quadtree(m_bodies);

            std::vector<astrophysics::QuadTreeNodeData> node_telemetry;
            root_tree.collectNodes(node_telemetry);

            for (const auto& node : node_telemetry) {
                auto* added_node = frame_msg.add_quadtree_nodes();
                *added_node = node;
            }
        }
    }
};

#endif