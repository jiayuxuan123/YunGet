package com.yunget.app.data.plugin.wasm

import java.nio.ByteBuffer
import java.nio.ByteOrder

class WasmTrapException(message: String) : RuntimeException(message)

/**
 * 零依赖纯 Kotlin WebAssembly 1.0 MVP 解释器。
 *
 * 设计约束：
 * - 不提供任何 WASI/环境默认权限，仅允许宿主显式注入 `env.yg_host_call`；
 * - 强制指令预算（[maxFuel]）与线性内存页上限（[maxMemoryPages]），杜绝死循环与 OOM；
 * - 与桌面端 `wazero` 运行同一套 `.wasm` 产物，保证双端行为一致。
 */
class WasmInstance(
    bytes: ByteArray,
    private val maxMemoryPages: Int = DEFAULT_MAX_MEMORY_PAGES,
    private val maxFuel: Long = DEFAULT_MAX_FUEL,
    private val hostCall: ((reqBytes: ByteArray, maxRespBytes: Int) -> ByteArray?)? = null,
) {
    companion object {
        const val DEFAULT_MAX_MEMORY_PAGES = 64 // 4 MiB
        const val DEFAULT_MAX_FUEL = 50_000_000L
        const val PAGE_SIZE = 65536
    }

    private data class FuncType(val params: IntArray, val results: IntArray)
    private data class GlobalDef(val type: Int, val mutable: Boolean, var value: Long)
    private data class CodeBody(val localTypes: IntArray, val code: ByteArray)
    private data class ExportDef(val name: String, val kind: Int, val index: Int)
    private data class ImportFunc(val module: String, val name: String, val typeIndex: Int)

    private val types = ArrayList<FuncType>()
    private val importFuncs = ArrayList<ImportFunc>()
    private val funcTypeIndices = ArrayList<Int>()
    private val codeBodies = ArrayList<CodeBody>()
    private val globals = ArrayList<GlobalDef>()
    private val exports = LinkedHashMap<String, ExportDef>()
    private var table: IntArray = IntArray(0)
    private var memory = ByteArray(0)
    private var memoryPages = 0
    private var memBuf = ByteBuffer.wrap(memory).order(ByteOrder.LITTLE_ENDIAN)
    private var remainingFuel = maxFuel

    private class Label(val kind: Int, val targetPc: Int, val stackHeight: Int, val arity: Int)

    init {
        parseAndInstantiate(bytes)
    }

    fun resetFuel(fuel: Long = maxFuel) {
        remainingFuel = fuel
    }

    fun readMemory(ptr: Int, len: Int): ByteArray {
        if (ptr < 0 || len < 0 || ptr.toLong() + len.toLong() > memory.size.toLong()) {
            throw WasmTrapException("memory read out of bounds: ptr=$ptr len=$len size=${memory.size}")
        }
        return memory.copyOfRange(ptr, ptr + len)
    }

    fun writeMemory(ptr: Int, data: ByteArray) {
        if (ptr < 0 || ptr.toLong() + data.size.toLong() > memory.size.toLong()) {
            throw WasmTrapException("memory write out of bounds: ptr=$ptr len=${data.size} size=${memory.size}")
        }
        System.arraycopy(data, 0, memory, ptr, data.size)
    }

    fun hasExport(name: String): Boolean = exports.containsKey(name)

    fun call(exportName: String, vararg args: Long): Long {
        val exp = exports[exportName] ?: throw WasmTrapException("missing export: $exportName")
        if (exp.kind != 0) throw WasmTrapException("export $exportName is not a function")
        return invokeFunc(exp.index, args)
    }

    private fun invokeFunc(funcIndex: Int, args: LongArray): Long {
        if (funcIndex < importFuncs.size) {
            return invokeImport(importFuncs[funcIndex], args)
        }
        val localFuncIdx = funcIndex - importFuncs.size
        val type = types[funcTypeIndices[localFuncIdx]]
        val body = codeBodies[localFuncIdx]
        val locals = LongArray(type.params.size + body.localTypes.size)
        for (i in type.params.indices) {
            locals[i] = if (i < args.size) args[i] else 0L
        }
        val code = body.code
        val stack = LongArray(256)
        var sp = 0
        val labels = ArrayList<Label>(32)
        labels.add(Label(0, code.size, 0, type.results.size))

        fun push(v: Long) {
            if (sp >= stack.size) throw WasmTrapException("operand stack overflow")
            stack[sp++] = v
        }
        fun pop(): Long {
            if (sp <= 0) throw WasmTrapException("operand stack underflow")
            return stack[--sp]
        }

        // Pre-index block/loop/if/else/end matching for fast branches.
        val pcMap = getOrBuildJumpMap(localFuncIdx, code)

        var pc = 0
        while (pc < code.size) {
            if (--remainingFuel < 0L) throw WasmTrapException("fuel_exhausted")
            val op = code[pc++].toInt() and 0xff
            when (op) {
                0x00 -> throw WasmTrapException("unreachable")
                0x01 -> {} // nop
                0x02 -> { // block
                    val btStart = pc
                    val arity = if ((code[btStart].toInt() and 0xff) == 0x40) 0 else 1
                    pc = skipBlockType(code, pc)
                    val endPc = pcMap.endOf[btStart - 1]
                    labels.add(Label(0, endPc, sp, arity))
                }
                0x03 -> { // loop
                    val btStart = pc
                    val arity = if ((code[btStart].toInt() and 0xff) == 0x40) 0 else 1
                    pc = skipBlockType(code, pc)
                    labels.add(Label(1, pc, sp, 0))
                }
                0x04 -> { // if
                    val opPc = pc - 1
                    val arity = if ((code[pc].toInt() and 0xff) == 0x40) 0 else 1
                    pc = skipBlockType(code, pc)
                    val cond = pop().toInt()
                    val endPc = pcMap.endOf[opPc]
                    val elsePc = pcMap.elseOf[opPc]
                    if (cond != 0) {
                        labels.add(Label(2, endPc, sp, arity))
                    } else if (elsePc >= 0) {
                        labels.add(Label(2, endPc, sp, arity))
                        pc = elsePc + 1
                    } else {
                        pc = endPc + 1
                    }
                }
                0x05 -> { // else
                    val lbl = labels.removeAt(labels.lastIndex)
                    pc = lbl.targetPc + 1
                }
                0x0b -> { // end
                    if (labels.size <= 1) break
                    labels.removeAt(labels.lastIndex)
                }
                0x0c -> { // br
                    val (depth, np) = readU32(code, pc)
                    pc = np
                    val targetIdx = labels.size - 1 - depth
                    val lbl = labels[targetIdx]
                    val retVal = if (lbl.arity > 0) pop() else 0L
                    sp = lbl.stackHeight
                    if (lbl.arity > 0) push(retVal)
                    if (lbl.kind == 1) {
                        while (labels.size - 1 > targetIdx) labels.removeAt(labels.lastIndex)
                        pc = lbl.targetPc
                    } else {
                        while (labels.size > targetIdx) labels.removeAt(labels.lastIndex)
                        if (labels.isEmpty()) break
                        pc = lbl.targetPc + 1
                    }
                }
                0x0d -> { // br_if
                    val (depth, np) = readU32(code, pc)
                    pc = np
                    val cond = pop().toInt()
                    if (cond != 0) {
                        val targetIdx = labels.size - 1 - depth
                        val lbl = labels[targetIdx]
                        val retVal = if (lbl.arity > 0) pop() else 0L
                        sp = lbl.stackHeight
                        if (lbl.arity > 0) push(retVal)
                        if (lbl.kind == 1) {
                            while (labels.size - 1 > targetIdx) labels.removeAt(labels.lastIndex)
                            pc = lbl.targetPc
                        } else {
                            while (labels.size > targetIdx) labels.removeAt(labels.lastIndex)
                            if (labels.isEmpty()) break
                            pc = lbl.targetPc + 1
                        }
                    }
                }
                0x0e -> { // br_table
                    val (count, np0) = readU32(code, pc)
                    pc = np0
                    val targets = IntArray(count)
                    for (i in 0 until count) {
                        val (t, npi) = readU32(code, pc)
                        targets[i] = t
                        pc = npi
                    }
                    val (defTarget, npEnd) = readU32(code, pc)
                    pc = npEnd
                    val idx = pop().toInt()
                    val depth = if (idx >= 0 && idx < targets.size) targets[idx] else defTarget
                    val targetIdx = labels.size - 1 - depth
                    val lbl = labels[targetIdx]
                    val retVal = if (lbl.arity > 0) pop() else 0L
                    sp = lbl.stackHeight
                    if (lbl.arity > 0) push(retVal)
                    if (lbl.kind == 1) {
                        while (labels.size - 1 > targetIdx) labels.removeAt(labels.lastIndex)
                        pc = lbl.targetPc
                    } else {
                        while (labels.size > targetIdx) labels.removeAt(labels.lastIndex)
                        if (labels.isEmpty()) break
                        pc = lbl.targetPc + 1
                    }
                }
                0x0f -> break // return
                0x10 -> { // call
                    val (calleeIdx, np) = readU32(code, pc)
                    pc = np
                    val ft = getFuncType(calleeIdx)
                    val cArgs = LongArray(ft.params.size)
                    for (i in cArgs.lastIndex downTo 0) cArgs[i] = pop()
                    val res = invokeFunc(calleeIdx, cArgs)
                    if (ft.results.isNotEmpty()) push(res)
                }
                0x11 -> { // call_indirect
                    val (typeIdx, np1) = readU32(code, pc)
                    val (_, np2) = readU32(code, np1)
                    pc = np2
                    val elemIdx = pop().toInt()
                    if (elemIdx < 0 || elemIdx >= table.size) throw WasmTrapException("indirect call out of bounds: $elemIdx")
                    val calleeIdx = table[elemIdx]
                    if (calleeIdx < 0) throw WasmTrapException("uninitialized table element: $elemIdx")
                    val ft = types[typeIdx]
                    val cArgs = LongArray(ft.params.size)
                    for (i in cArgs.lastIndex downTo 0) cArgs[i] = pop()
                    val res = invokeFunc(calleeIdx, cArgs)
                    if (ft.results.isNotEmpty()) push(res)
                }
                0x1a -> pop() // drop
                0x1b -> { // select
                    val c = pop().toInt()
                    val v2 = pop()
                    val v1 = pop()
                    push(if (c != 0) v1 else v2)
                }
                0x20 -> { val (i, np) = readU32(code, pc); pc = np; push(locals[i]) }
                0x21 -> { val (i, np) = readU32(code, pc); pc = np; locals[i] = pop() }
                0x22 -> { val (i, np) = readU32(code, pc); pc = np; val v = stack[sp - 1]; locals[i] = v }
                0x23 -> { val (i, np) = readU32(code, pc); pc = np; push(globals[i].value) }
                0x24 -> { val (i, np) = readU32(code, pc); pc = np; globals[i].value = pop() }

                // Loads
                0x28 -> { pc = readMemArgOffset(code, pc).let { (off, np) -> val a = pop().toInt() + off; push(memBuf.getInt(a).toLong() and 0xffffffffL); np } }
                0x29 -> { pc = readMemArgOffset(code, pc).let { (off, np) -> val a = pop().toInt() + off; push(memBuf.getLong(a)); np } }
                0x2c -> { pc = readMemArgOffset(code, pc).let { (off, np) -> val a = pop().toInt() + off; push(memory[a].toLong()); np } }
                0x2d -> { pc = readMemArgOffset(code, pc).let { (off, np) -> val a = pop().toInt() + off; push((memory[a].toInt() and 0xff).toLong()); np } }
                0x2e -> { pc = readMemArgOffset(code, pc).let { (off, np) -> val a = pop().toInt() + off; push(memBuf.getShort(a).toLong()); np } }
                0x2f -> { pc = readMemArgOffset(code, pc).let { (off, np) -> val a = pop().toInt() + off; push((memBuf.getShort(a).toInt() and 0xffff).toLong()); np } }
                0x30 -> { pc = readMemArgOffset(code, pc).let { (off, np) -> val a = pop().toInt() + off; push(memory[a].toLong()); np } }
                0x31 -> { pc = readMemArgOffset(code, pc).let { (off, np) -> val a = pop().toInt() + off; push((memory[a].toInt() and 0xff).toLong()); np } }
                0x32 -> { pc = readMemArgOffset(code, pc).let { (off, np) -> val a = pop().toInt() + off; push(memBuf.getShort(a).toLong()); np } }
                0x33 -> { pc = readMemArgOffset(code, pc).let { (off, np) -> val a = pop().toInt() + off; push((memBuf.getShort(a).toInt() and 0xffff).toLong()); np } }
                0x34 -> { pc = readMemArgOffset(code, pc).let { (off, np) -> val a = pop().toInt() + off; push(memBuf.getInt(a).toLong()); np } }
                0x35 -> { pc = readMemArgOffset(code, pc).let { (off, np) -> val a = pop().toInt() + off; push(memBuf.getInt(a).toLong() and 0xffffffffL); np } }

                // Stores
                0x36 -> { pc = readMemArgOffset(code, pc).let { (off, np) -> val v = pop().toInt(); val a = pop().toInt() + off; memBuf.putInt(a, v); np } }
                0x37 -> { pc = readMemArgOffset(code, pc).let { (off, np) -> val v = pop(); val a = pop().toInt() + off; memBuf.putLong(a, v); np } }
                0x3a -> { pc = readMemArgOffset(code, pc).let { (off, np) -> val v = pop().toByte(); val a = pop().toInt() + off; memory[a] = v; np } }
                0x3b -> { pc = readMemArgOffset(code, pc).let { (off, np) -> val v = pop().toShort(); val a = pop().toInt() + off; memBuf.putShort(a, v); np } }
                0x3c -> { pc = readMemArgOffset(code, pc).let { (off, np) -> val v = pop().toByte(); val a = pop().toInt() + off; memory[a] = v; np } }
                0x3d -> { pc = readMemArgOffset(code, pc).let { (off, np) -> val v = pop().toShort(); val a = pop().toInt() + off; memBuf.putShort(a, v); np } }
                0x3e -> { pc = readMemArgOffset(code, pc).let { (off, np) -> val v = pop().toInt(); val a = pop().toInt() + off; memBuf.putInt(a, v); np } }

                0x3f -> { pc++; push(memoryPages.toLong()) } // memory.size
                0x40 -> { // memory.grow
                    pc++
                    val delta = pop().toInt()
                    val oldPages = memoryPages
                    val newPages = oldPages + delta
                    if (delta < 0 || newPages > maxMemoryPages) {
                        push(-1L)
                    } else {
                        val grown = ByteArray(newPages * PAGE_SIZE)
                        System.arraycopy(memory, 0, grown, 0, memory.size)
                        memory = grown
                        memoryPages = newPages
                        memBuf = ByteBuffer.wrap(memory).order(ByteOrder.LITTLE_ENDIAN)
                        push(oldPages.toLong())
                    }
                }

                // Constants
                0x41 -> { val (v, np) = readS32(code, pc); pc = np; push(v.toLong() and 0xffffffffL) }
                0x42 -> { val (v, np) = readS64(code, pc); pc = np; push(v) }

                // i32 comparisons
                0x45 -> push(if (pop().toInt() == 0) 1L else 0L)
                0x46 -> { val b = pop().toInt(); val a = pop().toInt(); push(if (a == b) 1L else 0L) }
                0x47 -> { val b = pop().toInt(); val a = pop().toInt(); push(if (a != b) 1L else 0L) }
                0x48 -> { val b = pop().toInt(); val a = pop().toInt(); push(if (a < b) 1L else 0L) }
                0x49 -> { val b = pop().toInt(); val a = pop().toInt(); push(if (Integer.compareUnsigned(a, b) < 0) 1L else 0L) }
                0x4a -> { val b = pop().toInt(); val a = pop().toInt(); push(if (a > b) 1L else 0L) }
                0x4b -> { val b = pop().toInt(); val a = pop().toInt(); push(if (Integer.compareUnsigned(a, b) > 0) 1L else 0L) }
                0x4c -> { val b = pop().toInt(); val a = pop().toInt(); push(if (a <= b) 1L else 0L) }
                0x4d -> { val b = pop().toInt(); val a = pop().toInt(); push(if (Integer.compareUnsigned(a, b) <= 0) 1L else 0L) }
                0x4e -> { val b = pop().toInt(); val a = pop().toInt(); push(if (a >= b) 1L else 0L) }
                0x4f -> { val b = pop().toInt(); val a = pop().toInt(); push(if (Integer.compareUnsigned(a, b) >= 0) 1L else 0L) }

                // i64 comparisons
                0x50 -> push(if (pop() == 0L) 1L else 0L)
                0x51 -> { val b = pop(); val a = pop(); push(if (a == b) 1L else 0L) }
                0x52 -> { val b = pop(); val a = pop(); push(if (a != b) 1L else 0L) }
                0x53 -> { val b = pop(); val a = pop(); push(if (a < b) 1L else 0L) }
                0x54 -> { val b = pop(); val a = pop(); push(if (java.lang.Long.compareUnsigned(a, b) < 0) 1L else 0L) }
                0x55 -> { val b = pop(); val a = pop(); push(if (a > b) 1L else 0L) }
                0x56 -> { val b = pop(); val a = pop(); push(if (java.lang.Long.compareUnsigned(a, b) > 0) 1L else 0L) }
                0x57 -> { val b = pop(); val a = pop(); push(if (a <= b) 1L else 0L) }
                0x58 -> { val b = pop(); val a = pop(); push(if (java.lang.Long.compareUnsigned(a, b) <= 0) 1L else 0L) }
                0x59 -> { val b = pop(); val a = pop(); push(if (a >= b) 1L else 0L) }
                0x5a -> { val b = pop(); val a = pop(); push(if (java.lang.Long.compareUnsigned(a, b) >= 0) 1L else 0L) }

                // i32 numeric
                0x67 -> push(Integer.numberOfLeadingZeros(pop().toInt()).toLong())
                0x68 -> push(Integer.numberOfTrailingZeros(pop().toInt()).toLong())
                0x69 -> push(Integer.bitCount(pop().toInt()).toLong())
                0x6a -> { val b = pop().toInt(); val a = pop().toInt(); push((a + b).toLong() and 0xffffffffL) }
                0x6b -> { val b = pop().toInt(); val a = pop().toInt(); push((a - b).toLong() and 0xffffffffL) }
                0x6c -> { val b = pop().toInt(); val a = pop().toInt(); push((a * b).toLong() and 0xffffffffL) }
                0x6d -> { val b = pop().toInt(); val a = pop().toInt(); push((a / b).toLong() and 0xffffffffL) }
                0x6e -> { val b = pop().toInt(); val a = pop().toInt(); push(Integer.divideUnsigned(a, b).toLong() and 0xffffffffL) }
                0x6f -> { val b = pop().toInt(); val a = pop().toInt(); push((a % b).toLong() and 0xffffffffL) }
                0x70 -> { val b = pop().toInt(); val a = pop().toInt(); push(Integer.remainderUnsigned(a, b).toLong() and 0xffffffffL) }
                0x71 -> { val b = pop().toInt(); val a = pop().toInt(); push((a and b).toLong() and 0xffffffffL) }
                0x72 -> { val b = pop().toInt(); val a = pop().toInt(); push((a or b).toLong() and 0xffffffffL) }
                0x73 -> { val b = pop().toInt(); val a = pop().toInt(); push((a xor b).toLong() and 0xffffffffL) }
                0x74 -> { val b = pop().toInt() and 31; val a = pop().toInt(); push((a shl b).toLong() and 0xffffffffL) }
                0x75 -> { val b = pop().toInt() and 31; val a = pop().toInt(); push((a shr b).toLong() and 0xffffffffL) }
                0x76 -> { val b = pop().toInt() and 31; val a = pop().toInt(); push((a ushr b).toLong() and 0xffffffffL) }
                0x77 -> { val b = pop().toInt(); val a = pop().toInt(); push(Integer.rotateLeft(a, b).toLong() and 0xffffffffL) }
                0x78 -> { val b = pop().toInt(); val a = pop().toInt(); push(Integer.rotateRight(a, b).toLong() and 0xffffffffL) }

                // i64 numeric
                0x79 -> push(java.lang.Long.numberOfLeadingZeros(pop()).toLong())
                0x7a -> push(java.lang.Long.numberOfTrailingZeros(pop()).toLong())
                0x7b -> push(java.lang.Long.bitCount(pop()).toLong())
                0x7c -> { val b = pop(); val a = pop(); push(a + b) }
                0x7d -> { val b = pop(); val a = pop(); push(a - b) }
                0x7e -> { val b = pop(); val a = pop(); push(a * b) }
                0x7f -> { val b = pop(); val a = pop(); push(a / b) }
                0x80 -> { val b = pop(); val a = pop(); push(java.lang.Long.divideUnsigned(a, b)) }
                0x81 -> { val b = pop(); val a = pop(); push(a % b) }
                0x82 -> { val b = pop(); val a = pop(); push(java.lang.Long.remainderUnsigned(a, b)) }
                0x83 -> { val b = pop(); val a = pop(); push(a and b) }
                0x84 -> { val b = pop(); val a = pop(); push(a or b) }
                0x85 -> { val b = pop(); val a = pop(); push(a xor b) }
                0x86 -> { val b = pop().toInt() and 63; val a = pop(); push(a shl b) }
                0x87 -> { val b = pop().toInt() and 63; val a = pop(); push(a shr b) }
                0x88 -> { val b = pop().toInt() and 63; val a = pop(); push(a ushr b) }
                0x89 -> { val b = pop().toInt(); val a = pop(); push(java.lang.Long.rotateLeft(a, b)) }
                0x8a -> { val b = pop().toInt(); val a = pop(); push(java.lang.Long.rotateRight(a, b)) }

                // Conversions
                0xa7 -> push(pop().toInt().toLong() and 0xffffffffL) // i32.wrap_i64
                0xac -> push(pop().toInt().toLong()) // i64.extend_i32_s
                0xad -> push(pop() and 0xffffffffL) // i64.extend_i32_u
                0xc0 -> push(pop().toByte().toLong() and 0xffffffffL) // i32.extend8_s
                0xc1 -> push(pop().toShort().toLong() and 0xffffffffL) // i32.extend16_s
                0xc2 -> push(pop().toByte().toLong()) // i64.extend8_s
                0xc3 -> push(pop().toShort().toLong()) // i64.extend16_s
                0xc4 -> push(pop().toInt().toLong()) // i64.extend32_s

                // Bulk memory prefix (0xfc) in case compiler emits memory.copy / memory.fill
                0xfc -> {
                    val (sub, np) = readU32(code, pc)
                    pc = np
                    when (sub) {
                        10 -> { // memory.copy
                            pc += 2
                            val n = pop().toInt()
                            val src = pop().toInt()
                            val dst = pop().toInt()
                            System.arraycopy(memory, src, memory, dst, n)
                        }
                        11 -> { // memory.fill
                            pc += 1
                            val n = pop().toInt()
                            val v = pop().toByte()
                            val dst = pop().toInt()
                            java.util.Arrays.fill(memory, dst, dst + n, v)
                        }
                        else -> throw WasmTrapException("unsupported 0xfc sub-opcode: $sub")
                    }
                }
                else -> throw WasmTrapException("unsupported opcode: 0x${op.toString(16)} at pc=${pc - 1}")
            }
        }
        return if (type.results.isNotEmpty()) {
            if (sp > 0) stack[sp - 1] else 0L
        } else 0L
    }

    private fun invokeImport(imp: ImportFunc, args: LongArray): Long {
        if (imp.module == "env" && imp.name == "yg_host_call") {
            val cb = hostCall ?: return -1L
            val reqPtr = args[0].toInt()
            val reqLen = args[1].toInt()
            val respPtr = args[2].toInt()
            val respCap = args[3].toInt()
            val reqBytes = readMemory(reqPtr, reqLen)
            val respBytes = cb(reqBytes, respCap) ?: return -1L
            val n = minOf(respBytes.size, respCap)
            if (n > 0) writeMemory(respPtr, respBytes.copyOfRange(0, n))
            return n.toLong()
        }
        throw WasmTrapException("unsupported import: ${imp.module}.${imp.name}")
    }

    private fun getFuncType(funcIndex: Int): FuncType {
        val ti = if (funcIndex < importFuncs.size) importFuncs[funcIndex].typeIndex else funcTypeIndices[funcIndex - importFuncs.size]
        return types[ti]
    }

    private class JumpMap(val endOf: IntArray, val elseOf: IntArray)
    private val jumpCache = HashMap<Int, JumpMap>()

    private fun getOrBuildJumpMap(funcIdx: Int, code: ByteArray): JumpMap {
        jumpCache[funcIdx]?.let { return it }
        val endOf = IntArray(code.size) { -1 }
        val elseOf = IntArray(code.size) { -1 }
        val ctrlStack = ArrayList<Int>()
        var pc = 0
        while (pc < code.size) {
            val opPc = pc
            val op = code[pc++].toInt() and 0xff
            when (op) {
                0x02, 0x03, 0x04 -> {
                    ctrlStack.add(opPc)
                    pc = skipBlockType(code, pc)
                }
                0x05 -> {
                    if (ctrlStack.isNotEmpty()) elseOf[ctrlStack.last()] = opPc
                }
                0x0b -> {
                    if (ctrlStack.isNotEmpty()) {
                        val start = ctrlStack.removeAt(ctrlStack.lastIndex)
                        endOf[start] = opPc
                    }
                }
                0x0c, 0x0d, 0x10, 0x20, 0x21, 0x22, 0x23, 0x24 -> pc = readU32(code, pc).second
                0x0e -> {
                    val (cnt, np) = readU32(code, pc)
                    pc = np
                    for (i in 0..cnt) pc = readU32(code, pc).second
                }
                0x11 -> {
                    pc = readU32(code, pc).second
                    pc = readU32(code, pc).second
                }
                in 0x28..0x3e -> {
                    pc = readU32(code, pc).second
                    pc = readU32(code, pc).second
                }
                0x3f, 0x40 -> pc++
                0x41 -> pc = readS32(code, pc).second
                0x42 -> pc = readS64(code, pc).second
                0xfc -> {
                    val (sub, np) = readU32(code, pc)
                    pc = np
                    if (sub == 10) pc += 2 else if (sub == 11) pc += 1
                }
            }
        }
        return JumpMap(endOf, elseOf).also { jumpCache[funcIdx] = it }
    }

    private fun parseAndInstantiate(bytes: ByteArray) {
        require(bytes.size >= 8) { "wasm binary too short" }
        require(
            bytes[0] == 0x00.toByte() && bytes[1] == 'a'.code.toByte() &&
                bytes[2] == 's'.code.toByte() && bytes[3] == 'm'.code.toByte()
        ) { "invalid wasm magic" }
        var pos = 8
        while (pos < bytes.size) {
            val sectionId = bytes[pos++].toInt() and 0xff
            val (secLen, secStart) = readU32(bytes, pos)
            pos = secStart
            val secEnd = pos + secLen
            when (sectionId) {
                1 -> parseTypeSection(bytes, pos)
                2 -> parseImportSection(bytes, pos)
                3 -> parseFunctionSection(bytes, pos)
                4 -> parseTableSection(bytes, pos)
                5 -> parseMemorySection(bytes, pos)
                6 -> parseGlobalSection(bytes, pos)
                7 -> parseExportSection(bytes, pos)
                9 -> parseElementSection(bytes, pos)
                10 -> parseCodeSection(bytes, pos)
                11 -> parseDataSection(bytes, pos)
            }
            pos = secEnd
        }
    }

    private fun parseTypeSection(b: ByteArray, start: Int) {
        var (cnt, p) = readU32(b, start)
        repeat(cnt) {
            p++ // 0x60 func
            val (pcnt, p1) = readU32(b, p); p = p1
            val params = IntArray(pcnt) { b[p++].toInt() and 0xff }
            val (rcnt, p2) = readU32(b, p); p = p2
            val results = IntArray(rcnt) { b[p++].toInt() and 0xff }
            types.add(FuncType(params, results))
        }
    }

    private fun parseImportSection(b: ByteArray, start: Int) {
        var (cnt, p) = readU32(b, start)
        repeat(cnt) {
            val (mod, p1) = readName(b, p); p = p1
            val (name, p2) = readName(b, p); p = p2
            val kind = b[p++].toInt() and 0xff
            when (kind) {
                0 -> {
                    val (typeIdx, p3) = readU32(b, p); p = p3
                    importFuncs.add(ImportFunc(mod, name, typeIdx))
                }
                else -> throw WasmTrapException("unsupported import kind: $kind ($mod.$name)")
            }
        }
    }

    private fun parseFunctionSection(b: ByteArray, start: Int) {
        var (cnt, p) = readU32(b, start)
        repeat(cnt) {
            val (ti, np) = readU32(b, p); p = np
            funcTypeIndices.add(ti)
        }
    }

    private fun parseTableSection(b: ByteArray, start: Int) {
        var (cnt, p) = readU32(b, start)
        repeat(cnt) {
            p++ // elemtype
            val (flags, p1) = readU32(b, p); p = p1
            val (min, p2) = readU32(b, p); p = p2
            if ((flags and 1) != 0) p = readU32(b, p).second
            table = IntArray(min) { -1 }
        }
    }

    private fun parseMemorySection(b: ByteArray, start: Int) {
        var (cnt, p) = readU32(b, start)
        if (cnt > 0) {
            val (flags, p1) = readU32(b, p); p = p1
            val (min, p2) = readU32(b, p); p = p2
            if ((flags and 1) != 0) p = readU32(b, p).second
            require(min <= maxMemoryPages) { "initial memory pages $min exceed limit $maxMemoryPages" }
            memoryPages = min
            memory = ByteArray(min * PAGE_SIZE)
            memBuf = ByteBuffer.wrap(memory).order(ByteOrder.LITTLE_ENDIAN)
        }
    }

    private fun parseGlobalSection(b: ByteArray, start: Int) {
        var (cnt, p) = readU32(b, start)
        repeat(cnt) {
            val type = b[p++].toInt() and 0xff
            val mutable = (b[p++].toInt() and 0xff) != 0
            val (initVal, np) = evalConstExpr(b, p); p = np
            globals.add(GlobalDef(type, mutable, initVal))
        }
    }

    private fun parseExportSection(b: ByteArray, start: Int) {
        var (cnt, p) = readU32(b, start)
        repeat(cnt) {
            val (name, p1) = readName(b, p); p = p1
            val kind = b[p++].toInt() and 0xff
            val (idx, p2) = readU32(b, p); p = p2
            exports[name] = ExportDef(name, kind, idx)
        }
    }

    private fun parseElementSection(b: ByteArray, start: Int) {
        var (cnt, p) = readU32(b, start)
        repeat(cnt) {
            val (flags, p1) = readU32(b, p); p = p1
            if (flags == 0) {
                val (offset, p2) = evalConstExpr(b, p); p = p2
                val (fcnt, p3) = readU32(b, p); p = p3
                for (i in 0 until fcnt) {
                    val (fi, np) = readU32(b, p); p = np
                    val slot = offset.toInt() + i
                    if (slot in table.indices) table[slot] = fi
                }
            }
        }
    }

    private fun parseCodeSection(b: ByteArray, start: Int) {
        var (cnt, p) = readU32(b, start)
        repeat(cnt) {
            val (bodySize, bodyStart) = readU32(b, p)
            val bodyEnd = bodyStart + bodySize
            var lp = bodyStart
            val (declCnt, lp1) = readU32(b, lp); lp = lp1
            val localList = ArrayList<Int>()
            repeat(declCnt) {
                val (n, np1) = readU32(b, lp); lp = np1
                val t = b[lp++].toInt() and 0xff
                repeat(n) { localList.add(t) }
            }
            codeBodies.add(CodeBody(localList.toIntArray(), b.copyOfRange(lp, bodyEnd)))
            p = bodyEnd
        }
    }

    private fun parseDataSection(b: ByteArray, start: Int) {
        var (cnt, p) = readU32(b, start)
        repeat(cnt) {
            val (mode, p1) = readU32(b, p); p = p1
            if (mode == 0) {
                val (offset, p2) = evalConstExpr(b, p); p = p2
                val (len, p3) = readU32(b, p); p = p3
                System.arraycopy(b, p, memory, offset.toInt(), len)
                p += len
            } else {
                throw WasmTrapException("unsupported data segment mode: $mode")
            }
        }
    }

    private fun evalConstExpr(b: ByteArray, start: Int): Pair<Long, Int> {
        var p = start
        var v = 0L
        while (p < b.size) {
            val op = b[p++].toInt() and 0xff
            when (op) {
                0x41 -> { val r = readS32(b, p); v = r.first.toLong() and 0xffffffffL; p = r.second }
                0x42 -> { val r = readS64(b, p); v = r.first; p = r.second }
                0x23 -> { val r = readU32(b, p); v = globals[r.first].value; p = r.second }
                0x0b -> return v to p
                else -> throw WasmTrapException("unsupported const expr op: 0x${op.toString(16)}")
            }
        }
        return v to p
    }

    private fun skipBlockType(b: ByteArray, pc: Int): Int {
        val first = b[pc].toInt() and 0xff
        return if (first == 0x40 || first in 0x7b..0x7f) pc + 1 else readS32(b, pc).second
    }

    private fun readMemArgOffset(b: ByteArray, pc: Int): Pair<Int, Int> {
        val (_, np1) = readU32(b, pc) // align
        return readU32(b, np1) // offset
    }

    private fun readName(b: ByteArray, start: Int): Pair<String, Int> {
        val (len, np) = readU32(b, start)
        return String(b, np, len, Charsets.UTF_8) to (np + len)
    }

    private fun readU32(b: ByteArray, start: Int): Pair<Int, Int> {
        var result = 0
        var shift = 0
        var p = start
        while (true) {
            val byte = b[p++].toInt() and 0xff
            result = result or ((byte and 0x7f) shl shift)
            if ((byte and 0x80) == 0) return result to p
            shift += 7
        }
    }

    private fun readS32(b: ByteArray, start: Int): Pair<Int, Int> {
        var result = 0
        var shift = 0
        var p = start
        var byte: Int
        do {
            byte = b[p++].toInt() and 0xff
            result = result or ((byte and 0x7f) shl shift)
            shift += 7
        } while ((byte and 0x80) != 0)
        if (shift < 32 && (byte and 0x40) != 0) {
            result = result or (0.inv() shl shift)
        }
        return result to p
    }

    private fun readS64(b: ByteArray, start: Int): Pair<Long, Int> {
        var result = 0L
        var shift = 0
        var p = start
        var byte: Int
        do {
            byte = b[p++].toInt() and 0xff
            result = result or ((byte and 0x7f).toLong() shl shift)
            shift += 7
        } while ((byte and 0x80) != 0)
        if (shift < 64 && (byte and 0x40) != 0) {
            result = result or (0L.inv() shl shift)
        }
        return result to p
    }
}
