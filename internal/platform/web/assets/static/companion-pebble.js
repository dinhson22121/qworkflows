(function (root) {
  'use strict';

  const BODY = Object.freeze({ stacks: 8, slices: 12, flatten: 0.78 });
  const EYES = Object.freeze({ stacks: 6, slices: 8, radius: 0.18, spacing: 0.4, centerY: 0.08, centerZ: 0.9 });
  const BODY_COLOR = Object.freeze([0.36, 0.32, 0.28, 1]);
  const EYE_COLOR = Object.freeze([0.02, 0.018, 0.016, 1]);
  const EYE_CLOSED_SCALE = 0.12;
  const RADIUS_M = 0.075;
  const GLTF_FLOAT = 5126;
  const GLTF_USHORT = 5123;
  const GLB_MAGIC = 0x46546c67;
  const GLB_VERSION = 2;
  const CHUNK_JSON = 0x4e4f534a;
  const CHUNK_BIN = 0x004e4942;

  function irregularRadius(theta, phi) {
    return 1 + 0.06 * Math.sin(2 * theta + 0.7) * Math.cos(3 * phi) + 0.035 * Math.cos(3 * theta + 2 * phi + 0.3);
  }

  function sphereData(stacks, slices, radiusAt, flatten, centre) {
    const positions = [];
    for (let i = 0; i <= stacks; i++) {
      const theta = (Math.PI * i) / stacks;
      for (let j = 0; j <= slices; j++) {
        const phi = (2 * Math.PI * j) / slices;
        const r = radiusAt(theta, phi);
        positions.push(
          centre[0] + r * Math.sin(theta) * Math.cos(phi),
          centre[1] + r * Math.cos(theta) * flatten,
          centre[2] + r * Math.sin(theta) * Math.sin(phi),
        );
      }
    }
    const indices = [];
    const row = slices + 1;
    for (let i = 0; i < stacks; i++) {
      for (let j = 0; j < slices; j++) {
        const a = i * row + j;
        const b = a + row;
        indices.push(a, b, a + 1, a + 1, b, b + 1);
      }
    }
    return { positions, indices };
  }

  function mergeMeshes(first, second) {
    const offset = first.positions.length / 3;
    return {
      positions: [...first.positions, ...second.positions],
      indices: [...first.indices, ...second.indices.map((index) => index + offset)],
    };
  }

  function vertexNormals(positions, indices) {
    const normals = new Float32Array(positions.length);
    for (let k = 0; k < indices.length; k += 3) {
      const a = indices[k] * 3;
      const b = indices[k + 1] * 3;
      const c = indices[k + 2] * 3;
      const ux = positions[b] - positions[a];
      const uy = positions[b + 1] - positions[a + 1];
      const uz = positions[b + 2] - positions[a + 2];
      const vx = positions[c] - positions[a];
      const vy = positions[c + 1] - positions[a + 1];
      const vz = positions[c + 2] - positions[a + 2];
      const nx = uy * vz - uz * vy;
      const ny = uz * vx - ux * vz;
      const nz = ux * vy - uy * vx;
      for (const v of [a, b, c]) {
        normals[v] += nx;
        normals[v + 1] += ny;
        normals[v + 2] += nz;
      }
    }
    for (let v = 0; v < normals.length; v += 3) {
      const length = Math.hypot(normals[v], normals[v + 1], normals[v + 2]) || 1;
      normals[v] /= length;
      normals[v + 1] /= length;
      normals[v + 2] /= length;
    }
    return normals;
  }

  function toPart(name, mesh, color, translation) {
    const positions = Float32Array.from(mesh.positions);
    return {
      name,
      positions,
      normals: vertexNormals(positions, mesh.indices),
      indices: Uint16Array.from(mesh.indices),
      color,
      translation,
    };
  }

  function pebbleParts() {
    const body = sphereData(BODY.stacks, BODY.slices, irregularRadius, BODY.flatten, [0, 0, 0]);
    const left = sphereData(EYES.stacks, EYES.slices, () => EYES.radius, 1, [-EYES.spacing, 0, 0]);
    const right = sphereData(EYES.stacks, EYES.slices, () => EYES.radius, 1, [EYES.spacing, 0, 0]);
    const eyes = mergeMeshes(left, right);
    return [
      toPart('pebble-body', body, BODY_COLOR, undefined),
      toPart('pebble-eyes', eyes, EYE_COLOR, [0, EYES.centerY, EYES.centerZ]),
    ];
  }

  function padTo4(length) {
    return (4 - (length % 4)) % 4;
  }

  function layoutBuffers(parts) {
    const bufferViews = [];
    const accessors = [];
    const chunks = [];
    let offset = 0;
    const addView = (typed) => {
      const bytes = new Uint8Array(typed.buffer, typed.byteOffset, typed.byteLength);
      bufferViews.push({ buffer: 0, byteOffset: offset, byteLength: bytes.byteLength });
      chunks.push(bytes);
      offset += bytes.byteLength + padTo4(bytes.byteLength);
      return bufferViews.length - 1;
    };
    const addAccessor = (typed, componentType, type, extra = {}) => {
      const view = addView(typed);
      const count = type === 'SCALAR' ? typed.length : typed.length / 3;
      accessors.push({ bufferView: view, componentType, count, type, ...extra });
      return accessors.length - 1;
    };
    const meshes = parts.map((part, material) => {
      const min = [0, 1, 2].map((axis) => Math.min(...part.positions.filter((_, i) => i % 3 === axis)));
      const max = [0, 1, 2].map((axis) => Math.max(...part.positions.filter((_, i) => i % 3 === axis)));
      const position = addAccessor(part.positions, GLTF_FLOAT, 'VEC3', { min, max });
      const normal = addAccessor(part.normals, GLTF_FLOAT, 'VEC3');
      const index = addAccessor(part.indices, GLTF_USHORT, 'SCALAR');
      return { primitives: [{ attributes: { POSITION: position, NORMAL: normal }, indices: index, material }] };
    });
    return { bufferViews, accessors, chunks, byteLength: offset, meshes };
  }

  function materialFor(color) {
    return { pbrMetallicRoughness: { baseColorFactor: [...color], metallicFactor: 0, roughnessFactor: 0.9 } };
  }

  function buildJson(parts, layout) {
    return {
      asset: { version: '2.0', generator: 'qworkflows-pebble' },
      scene: 0,
      scenes: [{ nodes: parts.map((_, i) => i) }],
      nodes: parts.map((part, i) => ({
        name: part.name,
        mesh: i,
        ...(part.translation ? { translation: part.translation } : {}),
      })),
      meshes: layout.meshes,
      materials: parts.map((part) => materialFor(part.color)),
      accessors: layout.accessors,
      bufferViews: layout.bufferViews,
      buffers: [{ byteLength: layout.byteLength }],
    };
  }

  function joinChunks(chunks, byteLength) {
    const bin = new Uint8Array(byteLength);
    let offset = 0;
    for (const chunk of chunks) {
      bin.set(chunk, offset);
      offset += chunk.byteLength + padTo4(chunk.byteLength);
    }
    return bin;
  }

  function encodePebbleGlb() {
    const parts = pebbleParts();
    const layout = layoutBuffers(parts);
    const jsonText = JSON.stringify(buildJson(parts, layout));
    const jsonPadded = jsonText + ' '.repeat(padTo4(jsonText.length));
    const jsonBytes = new TextEncoder().encode(jsonPadded);
    const bin = joinChunks(layout.chunks, layout.byteLength);
    const total = 12 + 8 + jsonBytes.byteLength + 8 + bin.byteLength;
    const out = new ArrayBuffer(total);
    const view = new DataView(out);
    view.setUint32(0, GLB_MAGIC, true);
    view.setUint32(4, GLB_VERSION, true);
    view.setUint32(8, total, true);
    view.setUint32(12, jsonBytes.byteLength, true);
    view.setUint32(16, CHUNK_JSON, true);
    new Uint8Array(out, 20, jsonBytes.byteLength).set(jsonBytes);
    const binStart = 20 + jsonBytes.byteLength;
    view.setUint32(binStart, bin.byteLength, true);
    view.setUint32(binStart + 4, CHUNK_BIN, true);
    new Uint8Array(out, binStart + 8, bin.byteLength).set(bin);
    return out;
  }

  function disposeTree(object3d) {
    object3d.traverse((obj) => {
      obj.geometry?.dispose?.();
      const materials = Array.isArray(obj.material) ? obj.material : obj.material ? [obj.material] : [];
      for (const material of materials) material.dispose?.();
    });
  }

  function createHandle(scene, parent) {
    const eyes = scene.getObjectByName('pebble-eyes');
    let anchor = { x: 0, y: 0, z: 0 };
    parent.add(scene);
    return {
      setAnchor(next) {
        anchor = next;
      },
      apply(pose) {
        scene.position.set(anchor.x + pose.sway * RADIUS_M, anchor.y + pose.lift * RADIUS_M, anchor.z);
        scene.rotation.z = pose.tilt;
        scene.scale.set(RADIUS_M, RADIUS_M * pose.squash, RADIUS_M);
        if (eyes) eyes.scale.y = EYE_CLOSED_SCALE + (1 - EYE_CLOSED_SCALE) * pose.eyeOpen;
      },
      dispose() {
        parent.remove(scene);
        disposeTree(scene);
      },
    };
  }

  function attachPebble(engine, parent) {
    return Promise.resolve()
      .then(() => new engine.GLTFLoader().parseAsync(encodePebbleGlb(), ''))
      .then((gltf) => createHandle(gltf.scene, parent))
      .catch(() => null);
  }

  const api = { pebbleParts, encodePebbleGlb, attachPebble, RADIUS_M };
  root.QWCompanionPebble = api;
  if (typeof module === 'object' && module.exports) {
    module.exports = api;
  }
}(typeof globalThis !== 'undefined' ? globalThis : this));
