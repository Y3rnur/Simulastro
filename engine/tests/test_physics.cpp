#include <cassert>
#include <cmath>
#include <iostream>
#include "body.hpp"
#include "quadtree.hpp"

// helper for floating point comparisons
bool approxEqual(double a, double b, double eps = 1e-6) {
    return std::fabs(a - b) < eps;
}

void testRadiusFromMass() {
    // V = m / rho = 2000 / 2000 = 1.0 m^3 -> (4/3)*pi*r^3 = 1 -> r = cbrt(3 / (4*pi))
    double r = Body::radiusFromMass(2000.0, 2000.0);
    double expected = std::cbrt(3.0 / (4.0 * 3.14159265358979323846));
    assert(approxEqual(r, expected, 1e-9));
    std::cout << "[PASS] testRadiusFromMass\n";
}

void testQuadTreeSubdivisionAndCenterOfMass() {
    // root centered at (0, 0) spanning 1000x1000
    QuadTreeNode root(0.0, 0.0, 1000.0, 1000.0);

    // place two bodies in the NE quadrant (x > 0, y < 0 in your getQuadrant convention)
    Body b1(1, 100.0, 100.0, -100.0, 0.0, 0.0);
    Body b2(2, 300.0, 300.0, -300.0, 0.0, 0.0);

    root.insert(&b1);
    assert(!root.is_internal);
    assert(approxEqual(root.mass, 100.0));

    root.insert(&b2);
    // root must subdivide because two bodies collided in the same leaf
    assert(root.is_internal);
    assert(root.body == nullptr);
    assert(approxEqual(root.mass, 400.0));

    // weighted center of mass: (100 * 100 + 300 * 300) / 400 = 100000 / 400 = 250.0
    assert(approxEqual(root.com_x, 250.0));
    assert(approxEqual(root.com_y, -250.0));
    std::cout << "[PASS] testQuadTreeSubdivisionAndCenterOfMass\n";
}

void testGravitationalForceSymmetry() {
    QuadTreeNode root(0.0, 0.0, 2000.0, 2000.0);

    // two equal masses placed symmetrically on the X-axis at x = -100 and x = +100
    Body left(1, 1.0e12, -100.0, 0.0, 0.0, 0.0);
    Body right(2, 1.0e12, 100.0, 0.0, 0.0, 0.0);

    root.insert(&left);
    root.insert(&right);

    double ax_left = 0.0, ay_left = 0.0;
    double ax_right = 0.0, ay_right = 0.0;

    root.calculateForce(left, ax_left, ay_left, 0.5);
    root.calculateForce(right, ax_right, ay_right, 0.5);

    // left body must be pulled right (+ax), right body pulled left (-ax) with equal magnitude
    assert(ax_left > 0.0);
    assert(approxEqual(ax_left, -ax_right, 1e-12));
    assert(approxEqual(ay_left, 0.0, 1e-12));
    assert(approxEqual(ay_right, 0.0, 1e-12));
    std::cout << "[PASS] testGravitationalForceSymmetry\n";
}

int main() {
    std::cout << "Running C++ Physics & Quadtree unit tests...\n";
    testRadiusFromMass();
    testQuadTreeSubdivisionAndCenterOfMass();
    testGravitationalForceSymmetry();
    std::cout << "All C++ unit tests passed!\n";
    return 0;
}